use crate::{AppState, anvil::EthApi};
use actix_web::{HttpResponse, get, post, web};
use alloy_primitives::{Address, U256};
use alloy_rpc_types::eth::{BlockId, BlockNumberOrTag};
use eyre::{Result, eyre};
use serde::Deserialize;
use std::{collections::HashMap, time::Duration};
use tokio::{task::JoinHandle, time};

#[derive(Default)]
pub struct TimeMachine {
    setup_blocks: HashMap<u64, u64>,
    speed: Option<(u64, JoinHandle<()>)>,
    stopped: bool,
}

impl TimeMachine {
    fn multiplier(&self) -> u64 {
        self.speed.as_ref().map_or(1, |(speed, _)| *speed)
    }

    async fn stop_speed(&mut self) {
        if let Some((_, task)) = self.speed.take() {
            task.abort();
            let _ = task.await;
        }
    }

    pub async fn shutdown(&mut self) {
        self.stopped = true;
        self.stop_speed().await;
    }

    async fn set_speed(&mut self, nodes: Vec<(u64, EthApi)>, speed: u64) {
        if speed == self.multiplier() {
            return;
        }
        self.stop_speed().await;
        if speed > 1 {
            let task = tokio::spawn(async move {
                // Anvil supplies the first second of chain time. Add the extra
                // seconds independently of each chain's mining mode.
                let step = Duration::from_secs(1);
                let mut tick = time::interval_at(time::Instant::now() + step, step);
                loop {
                    tick.tick().await;
                    for (_, api) in &nodes {
                        if let Err(err) = api.evm_increase_time(U256::from(speed - 1)).await {
                            eprintln!("fast-forward clock update failed: {err}");
                        }
                    }
                }
            });
            self.speed = Some((speed, task));
        }
    }

    fn checkpoint(&mut self, nodes: &[(u64, EthApi)]) -> Result<()> {
        for (chain, api) in nodes {
            self.setup_blocks.insert(*chain, api.block_number()?.to());
        }
        Ok(())
    }
}

#[derive(Deserialize)]
#[serde(tag = "action", content = "value", rename_all = "lowercase")]
enum Action {
    Checkpoint(u64),
    Rewind(u64),
    FastForward(u64),
    Skip(u64),
}

#[get("/timemachine/{id}")]
async fn read_speed(state: web::Data<AppState>, id: web::Path<String>) -> HttpResponse {
    let machine = {
        let nodes = state.nodes.lock().await;
        let Some(entry) = nodes.get(id.as_str()) else {
            return HttpResponse::NotFound().body("This instance is no longer running");
        };
        entry.time_machine.clone()
    };
    HttpResponse::Ok().json(machine.lock().await.multiplier())
}

#[post("/timemachine/{id}")]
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
        (entry.time_machine.clone(), nodes)
    };
    nodes.sort_unstable_by_key(|(chain, _)| *chain);
    let mut machine = machine.lock().await;
    if machine.stopped {
        return HttpResponse::NotFound().body("This instance is no longer running");
    }

    let result = match action.into_inner() {
        Action::Checkpoint(0) => machine.checkpoint(&nodes),
        Action::FastForward(speed) if speed > 0 => {
            machine.set_speed(nodes, speed).await;
            Ok(())
        }
        Action::Rewind(seconds) if seconds > 0 => {
            rewind(&nodes, &machine.setup_blocks, seconds).await
        }
        Action::Skip(seconds) if seconds > 0 => skip(&nodes, seconds).await,
        _ => return HttpResponse::BadRequest().body("Invalid time machine value"),
    };
    match result {
        Ok(()) => HttpResponse::Ok().finish(),
        Err(err) => {
            eprintln!("time machine for {id}: {err:#}");
            HttpResponse::Conflict().body(err.to_string())
        }
    }
}

async fn skip(nodes: &[(u64, EthApi)], seconds: u64) -> Result<()> {
    for (chain, api) in nodes {
        api.anvil_mine(Some(U256::ONE), Some(U256::from(seconds)))
            .await
            .map_err(|err| eyre!("Could not skip time on chain {chain}: {err}"))?;
    }
    Ok(())
}

async fn rewind(nodes: &[(u64, EthApi)], setup: &HashMap<u64, u64>, seconds: u64) -> Result<()> {
    let mut paused = Vec::new();
    let result = async {
        // Keep the head stable between finding the target and rolling back to it.
        for (_, api) in nodes {
            if !api.anvil_get_mining_paused()? {
                paused.push(api);
                api.anvil_set_mining_paused(true).await?;
            }
        }

        let mut depths = Vec::new();
        for (chain, api) in nodes {
            let floor = *setup
                .get(chain)
                .ok_or_else(|| eyre!("Rewind is unavailable"))?;
            let depth = rewind_depth(api, floor, seconds).await?;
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
        if let Err(err) = api.anvil_set_mining_paused(false).await {
            eprintln!("could not resume mining after rewind: {err}");
        }
    }
    result
}

async fn rewind_depth(api: &EthApi, floor: u64, seconds: u64) -> Result<u64> {
    let head: u64 = api.block_number()?.to();
    let target = block_timestamp(api, head).await?.saturating_sub(seconds);
    let (mut low, mut high) = (floor.min(head), head);
    while low < high {
        let mid = low + (high - low).div_ceil(2);
        if block_timestamp(api, mid).await? <= target {
            low = mid;
        } else {
            high = mid - 1;
        }
    }
    if low < head {
        // Check state availability before rolling back any chain.
        api.balance(Address::ZERO, Some(BlockId::number(low)))
            .await
            .map_err(|_| eyre!("The requested rewind is outside retained chain history"))?;
    }
    Ok(head - low)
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
                time_machine: Default::default(),
            },
        );
        let app = test::init_service(
            App::new()
                .app_data(state.clone())
                .service(read_speed)
                .service(change_time),
        )
        .await;
        let endpoint = "/timemachine/test";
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

        for (action, value) in [("rewind", 600), ("fastforward", 4)] {
            let request = test::TestRequest::post()
                .uri(endpoint)
                .set_json(json!({"action": action, "value": value}))
                .to_request();
            assert_eq!(
                test::call_service(&app, request).await.status(),
                StatusCode::OK
            );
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
}
