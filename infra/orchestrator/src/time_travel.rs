use crate::{AppState, anvil::EthApi};
use actix_web::{HttpResponse, get, post, web};
use alloy_primitives::{Address, U256};
use alloy_rpc_types::eth::{BlockId, BlockNumberOrTag};
use eyre::{Result, eyre};
use serde::Deserialize;
use std::{collections::HashMap, sync::Arc, time::Duration};
use tokio::{
    sync::{RwLock, oneshot},
    task::JoinHandle,
    time,
};

const MAX_SKIP_BLOCKS: u64 = 100_000;

#[derive(Default)]
pub struct TimeTravel {
    setup_blocks: HashMap<u64, u64>,
    speed: u32,
    speed_tasks: Vec<SpeedTask>,
    mining: Arc<RwLock<()>>,
    stopped: bool,
}

struct SpeedTask {
    stop: oneshot::Sender<()>,
    task: JoinHandle<()>,
    paused_miner: Option<EthApi>,
}

impl TimeTravel {
    fn multiplier(&self) -> u32 {
        self.speed.max(1)
    }

    async fn stop_speed(&mut self) {
        for SpeedTask {
            stop,
            task,
            paused_miner,
        } in self.speed_tasks.drain(..)
        {
            let _ = stop.send(());
            let _ = task.await;
            if let Some(api) = paused_miner {
                resume_mining(&api).await;
            }
        }
    }

    pub async fn shutdown(&mut self) {
        self.stopped = true;
        self.stop_speed().await;
    }

    async fn set_speed(&mut self, nodes: &[(u64, EthApi)], speed: u32) -> Result<()> {
        if speed == self.multiplier() {
            return Ok(());
        }
        self.stop_speed().await;
        self.speed = 1;
        if speed > 1 {
            for (chain, api) in nodes {
                match start_speed_task(*chain, api.clone(), speed, self.mining.clone()).await {
                    Ok(task) => self.speed_tasks.push(task),
                    Err(err) => {
                        self.stop_speed().await;
                        return Err(err);
                    }
                }
            }
        }
        self.speed = speed;
        Ok(())
    }

    fn checkpoint(&mut self, nodes: &[(u64, EthApi)]) -> Result<()> {
        for (chain, api) in nodes {
            self.setup_blocks.insert(*chain, api.block_number()?.to());
        }
        Ok(())
    }
}

async fn start_speed_task(
    chain: u64,
    api: EthApi,
    speed: u32,
    mining: Arc<RwLock<()>>,
) -> Result<SpeedTask> {
    let base_interval = if api.anvil_get_mining_paused()? {
        None
    } else {
        api.anvil_get_interval_mining()?
    };
    let paused_miner = if base_interval.is_some() {
        api.anvil_set_mining_paused(true).await?;
        Some(api.clone())
    } else {
        None
    };
    let step = base_interval.map_or(Duration::from_secs(1), |seconds| {
        (Duration::from_secs(seconds) / speed).max(Duration::from_millis(1))
    });
    let (stop, mut stop_signal) = oneshot::channel();
    let task = tokio::spawn(async move {
        let mut tick = time::interval_at(time::Instant::now() + step, step);
        tick.set_missed_tick_behavior(time::MissedTickBehavior::Skip);
        loop {
            tokio::select! {
                biased;
                _ = &mut stop_signal => break,
                _ = tick.tick() => {}
            }
            // Skip and Rewind own the writer while changing the canonical chain.
            let Ok(_mining) = mining.try_read() else {
                continue;
            };
            let result: Result<()> = async {
                if let Some(seconds) = base_interval {
                    let head = api.block_number()?.to();
                    let timestamp = block_timestamp(&api, head).await?.saturating_add(seconds);
                    api.evm_set_next_block_timestamp(timestamp)?;
                    api.anvil_mine(None, None).await?;
                } else {
                    // On-demand chains keep their mining mode and accelerate their clock.
                    api.evm_increase_time(U256::from(speed - 1)).await?;
                }
                Ok(())
            }
            .await;
            if let Err(err) = result {
                eprintln!("fast-forward on chain {chain} failed: {err}");
            }
        }
    });
    Ok(SpeedTask {
        stop,
        task,
        paused_miner,
    })
}

#[derive(Deserialize)]
#[serde(tag = "action", content = "value", rename_all = "snake_case")]
enum Action {
    Checkpoint(u64),
    Rewind(u64),
    RewindBlocks(u64),
    #[serde(rename = "fastforward")]
    FastForward(u32),
    Skip(u64),
    SkipBlocks(u64),
}

#[derive(Clone, Copy)]
enum Distance {
    Seconds(u64),
    Blocks(u64),
}

#[get("/time_travel/{id}")]
async fn read_speed(state: web::Data<AppState>, id: web::Path<String>) -> HttpResponse {
    let machine = {
        let nodes = state.nodes.lock().await;
        let Some(entry) = nodes.get(id.as_str()) else {
            return HttpResponse::NotFound().body("This instance is no longer running");
        };
        entry.time_travel.clone()
    };
    HttpResponse::Ok().json(machine.lock().await.multiplier())
}

#[post("/time_travel/{id}")]
async fn change_time(
    state: web::Data<AppState>,
    id: web::Path<String>,
    action: web::Json<Action>,
) -> HttpResponse {
    let (machine, mut nodes) = {
        let all_nodes = state.nodes.lock().await;
        let Some(entry) = all_nodes.get(id.as_str()) else {
            return HttpResponse::NotFound().body("This instance is no longer running");
        };
        let nodes: Vec<_> = entry
            .nodes
            .iter()
            .map(|(&chain, node)| (chain, node.api.clone()))
            .collect();
        (entry.time_travel.clone(), nodes)
    };
    nodes.sort_unstable_by_key(|(chain, _)| *chain);
    // Finish restoring the mining state even if the client stops waiting for the response.
    let id = id.into_inner();
    match tokio::spawn(async move { apply_action(machine, nodes, action.into_inner()).await }).await
    {
        Ok(Ok(())) => HttpResponse::Ok().finish(),
        Ok(Err(err)) => {
            eprintln!("time travel for {id}: {err:#}");
            HttpResponse::Conflict().body(err.to_string())
        }
        Err(err) => {
            eprintln!("time travel task for {id} failed: {err}");
            HttpResponse::InternalServerError().body("Time travel task failed")
        }
    }
}

async fn apply_action(
    machine: Arc<tokio::sync::Mutex<TimeTravel>>,
    nodes: Vec<(u64, EthApi)>,
    action: Action,
) -> Result<()> {
    let mut machine = machine.lock().await;
    if machine.stopped {
        return Err(eyre!("This instance is no longer running"));
    }

    match action {
        Action::Checkpoint(0) => machine.checkpoint(&nodes),
        Action::FastForward(speed) if speed > 0 => machine.set_speed(&nodes, speed).await,
        Action::Rewind(seconds) if seconds > 0 => {
            let _mining = machine.mining.write().await;
            rewind(&nodes, &machine.setup_blocks, Distance::Seconds(seconds)).await
        }
        Action::RewindBlocks(blocks) if blocks > 0 => {
            let _mining = machine.mining.write().await;
            rewind(&nodes, &machine.setup_blocks, Distance::Blocks(blocks)).await
        }
        Action::Skip(seconds) if seconds > 0 => {
            let _mining = machine.mining.write().await;
            skip(&nodes, Distance::Seconds(seconds)).await
        }
        Action::SkipBlocks(blocks) if (1..=MAX_SKIP_BLOCKS).contains(&blocks) => {
            let _mining = machine.mining.write().await;
            skip(&nodes, Distance::Blocks(blocks)).await
        }
        _ => Err(eyre!("Invalid time travel value")),
    }
}

async fn pause_mining(nodes: &[(u64, EthApi)], paused: &mut Vec<EthApi>) -> Result<()> {
    for (_, api) in nodes {
        if !api.anvil_get_mining_paused()? {
            paused.push(api.clone());
            api.anvil_set_mining_paused(true).await?;
        }
    }
    Ok(())
}

async fn resume_mining(api: &EthApi) {
    if let Err(err) = api.anvil_set_mining_paused(false).await {
        eprintln!("could not resume mining after time travel: {err}");
    }
}

async fn skip(nodes: &[(u64, EthApi)], distance: Distance) -> Result<()> {
    let mut paused = Vec::new();
    let result = async {
        pause_mining(nodes, &mut paused).await?;
        for (chain, api) in nodes {
            let (count, interval) = match distance {
                Distance::Seconds(seconds) => (1, seconds),
                Distance::Blocks(blocks) => {
                    let interval = api.anvil_get_interval_mining()?.unwrap_or(1);
                    (blocks, interval)
                }
            };
            api.anvil_mine(Some(U256::from(count)), Some(U256::from(interval)))
                .await
                .map_err(|err| eyre!("Could not skip time on chain {chain}: {err}"))?;
        }
        Ok(())
    }
    .await;
    for api in paused {
        resume_mining(&api).await;
    }
    result
}

async fn rewind(
    nodes: &[(u64, EthApi)],
    setup: &HashMap<u64, u64>,
    distance: Distance,
) -> Result<()> {
    let mut paused = Vec::new();
    let result = async {
        // Keep the head stable between finding the target and rolling back to it.
        pause_mining(nodes, &mut paused).await?;

        let mut depths = Vec::new();
        for (chain, api) in nodes {
            let floor = *setup
                .get(chain)
                .ok_or_else(|| eyre!("Rewind is unavailable"))?;
            let depth = rewind_depth(api, floor, distance).await?;
            depths.push((chain, api, depth));
        }
        for (chain, api, depth) in depths {
            if depth > 0 {
                api.anvil_rollback(Some(depth))
                    .await
                    .map_err(|err| eyre!("Could not rewind chain {chain}: {err}"))?;
            }
        }
        Ok(())
    }
    .await;
    for api in paused {
        resume_mining(&api).await;
    }
    result
}

async fn rewind_depth(api: &EthApi, floor: u64, distance: Distance) -> Result<u64> {
    let head: u64 = api.block_number()?.to();
    let floor = floor.min(head);
    let target_block = match distance {
        Distance::Blocks(blocks) => head.saturating_sub(blocks).max(floor),
        Distance::Seconds(seconds) => {
            let target_time = block_timestamp(api, head).await?.saturating_sub(seconds);
            let (mut low, mut high) = (floor, head);
            while low < high {
                let mid = low + (high - low).div_ceil(2);
                if block_timestamp(api, mid).await? <= target_time {
                    low = mid;
                } else {
                    high = mid - 1;
                }
            }
            low
        }
    };
    if target_block < head {
        // Check state availability before rolling back any chain.
        api.balance(Address::ZERO, Some(BlockId::number(target_block)))
            .await
            .map_err(|_| eyre!("The requested rewind is outside retained chain history"))?;
    }
    Ok(head - target_block)
}

async fn block_timestamp(api: &EthApi, number: u64) -> Result<u64> {
    let header = api
        .header_by_number(BlockNumberOrTag::Number(number))
        .await?
        .ok_or_else(|| eyre!("The requested rewind block is unavailable"))?;
    Ok(header.inner.timestamp)
}

#[cfg(test)]
mod tests {
    use super::*;
    use actix_web::{App, http::StatusCode, test};
    use serde_json::json;

    #[actix_web::test]
    async fn controls_change_chain_time_and_keep_setup() {
        let chain = 1;
        let node =
            crate::spawn_supervised_node(crate::anvil::create_config(chain, 0, None, None), chain)
                .await
                .unwrap();
        let api = node.api.clone();
        api.mine_one().await.unwrap();

        let state = web::Data::new(AppState::new());
        state.nodes.lock().await.insert(
            "test".into(),
            crate::NodeEntry {
                nodes: HashMap::from([(chain, node)]),
                screener: None,
                time_travel: Default::default(),
            },
        );
        let app = test::init_service(
            App::new()
                .app_data(state.clone())
                .service(read_speed)
                .service(change_time),
        )
        .await;
        let endpoint = "/time_travel/test";
        let initial_speed: u64 = test::call_and_read_body_json(
            &app,
            test::TestRequest::get().uri(endpoint).to_request(),
        )
        .await;
        assert_eq!(initial_speed, 1);

        let setup_time = block_timestamp(&api, 1).await.unwrap();
        for (action, value) in [("checkpoint", 0), ("skip", 300)] {
            let request = test::TestRequest::post()
                .uri(endpoint)
                .set_json(json!({"action": action, "value": value}))
                .to_request();
            assert_eq!(
                test::call_service(&app, request).await.status(),
                StatusCode::OK
            );
        }
        assert!(block_timestamp(&api, 2).await.unwrap() >= setup_time + 300);

        for (action, value, height) in [
            ("skip_blocks", 3, 5),
            ("rewind_blocks", 2, 3),
            ("rewind", 600, 1),
            ("fastforward", 4, 1),
        ] {
            let request = test::TestRequest::post()
                .uri(endpoint)
                .set_json(json!({"action": action, "value": value}))
                .to_request();
            assert_eq!(
                test::call_service(&app, request).await.status(),
                StatusCode::OK
            );
            assert_eq!(api.block_number().unwrap(), U256::from(height));
        }
        assert_eq!(api.block_number().unwrap(), U256::ONE);
        assert_eq!(block_timestamp(&api, 1).await.unwrap(), setup_time);
        assert!(!api.anvil_get_mining_paused().unwrap());

        time::sleep(Duration::from_millis(1_100)).await;
        api.mine_one().await.unwrap();
        assert!(block_timestamp(&api, 2).await.unwrap() >= setup_time + 4);

        let request = test::TestRequest::post()
            .uri(endpoint)
            .set_json(json!({"action": "fastforward", "value": 1}))
            .to_request();
        assert_eq!(
            test::call_service(&app, request).await.status(),
            StatusCode::OK
        );
        let reset_speed: u64 = test::call_and_read_body_json(
            &app,
            test::TestRequest::get().uri(endpoint).to_request(),
        )
        .await;
        assert_eq!(reset_speed, 1);
        state
            .nodes
            .lock()
            .await
            .remove("test")
            .unwrap()
            .shutdown()
            .await;
    }

    #[actix_web::test]
    async fn interval_fast_forward_mines_faster_and_restores_normal_mining() {
        let node = crate::spawn_supervised_node(crate::anvil::create_config(1, 2, None, None), 1)
            .await
            .unwrap();
        let api = node.api.clone();
        let mut travel = TimeTravel::default();
        let nodes = [(1, api.clone())];
        travel.set_speed(&nodes, 8).await.unwrap();
        assert!(api.anvil_get_mining_paused().unwrap());
        let start: u64 = api.block_number().unwrap().to();
        time::timeout(Duration::from_millis(1_500), async {
            while api.block_number().unwrap().to::<u64>() < start + 2 {
                time::sleep(Duration::from_millis(25)).await;
            }
        })
        .await
        .unwrap();
        assert_eq!(
            block_timestamp(&api, start + 2).await.unwrap()
                - block_timestamp(&api, start + 1).await.unwrap(),
            2
        );
        travel.set_speed(&nodes, 1).await.unwrap();
        assert!(!api.anvil_get_mining_paused().unwrap());
        assert_eq!(api.anvil_get_interval_mining().unwrap(), Some(2));
        travel.shutdown().await;
        node.shutdown().await;
    }
}
