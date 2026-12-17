package interop

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"blockchain.hanz.dev/manager/types"
	"github.com/ddo/rq"
)

var ORCHESTRATOR_BASE = "http://orchestrator:8080"

// DeployQuery renders the orchestrator deploy parameters for a set of chains.
// The three comma separated lists are parallel: entry i of each list describes
// the chain at entry i of `chains`. It returns nil when there is nothing to
// describe, which lets the caller post without a query string.
//
// `challenge` tells the orchestrator which challenge is being deployed so it can
// fetch that challenge's deploy-time hooks (genesis documents and precompiles)
// before the nodes spawn.
func DeployQuery(chains []types.ChainConfig, challenge string) url.Values {
	if len(chains) == 0 {
		return nil
	}

	ids := make([]string, len(chains))
	blockTimes := make([]string, len(chains))
	txOrders := make([]string, len(chains))
	for i, chain := range chains {
		ids[i] = strconv.FormatUint(chain.ChainId, 10)
		// Mine setup transactions immediately unless the author specified a cadence.
		blockTimes[i] = "0"
		if chain.BlockTime != nil {
			blockTimes[i] = strconv.FormatUint(*chain.BlockTime, 10)
		}
		txOrders[i] = chain.EffectiveTxOrder()
	}

	params := url.Values{}
	params.Set("chains", strings.Join(ids, ","))
	params.Set("block_times", strings.Join(blockTimes, ","))
	params.Set("tx_orders", strings.Join(txOrders, ","))
	if challenge != "" {
		params.Set("challenge", challenge)
	}
	return params
}

func Deploy(pea types.Pea, config *types.ChallengeConfig) error {
	query := ""
	if params := DeployQuery(config.NormalizedChains(), pea.ChallengeHash); params != nil {
		seconds, blocks := config.TimeTravel.RewindHistory()
		if seconds > 0 {
			params.Set("rewind_seconds", strconv.FormatUint(seconds, 10))
		}
		if blocks > 0 {
			params.Set("rewind_blocks", strconv.FormatUint(blocks, 10))
		}
		query = "?" + params.Encode()
	}

	r := rq.Post(ORCHESTRATOR_BASE + "/deploy/" + pea.Id + query)
	req, err := r.ParseRequest()
	if err != nil {
		return fmt.Errorf("failed to parse orchestrator request: %w", err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("orchestrator request failed: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("orchestrator returned status %d", res.StatusCode)
	}

	return nil
}

var miningClient = &http.Client{Timeout: 5 * time.Second}

// FinishSetup starts the default block timer before checkpointing or publishing
// the instance. Use the original chain list even if the worker reported a subset.
func FinishSetup(pea types.Pea, config *types.ChallengeConfig) error {
	for _, chain := range config.NormalizedChains() {
		if chain.BlockTime != nil {
			continue
		}
		endpoint := fmt.Sprintf("%s/anvil/%s/%d", ORCHESTRATOR_BASE, pea.Id, chain.ChainId)
		if err := setIntervalMining(endpoint, chain.EffectiveBlockTime()); err != nil {
			return fmt.Errorf("chain %d: %w", chain.ChainId, err)
		}
	}
	return nil
}

func setIntervalMining(endpoint string, seconds uint64) error {
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"anvil_setIntervalMining","params":[%d]}`, seconds)
	res, err := miningClient.Post(endpoint, "application/json", strings.NewReader(body))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("mining RPC returned %s", res.Status)
	}
	// Anvil returns a null result on success. A JSON-RPC error can also be HTTP 200.
	var reply struct {
		Result json.RawMessage           `json:"result"`
		Error  *struct{ Message string } `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&reply); err != nil {
		return err
	}
	if reply.Error != nil {
		return fmt.Errorf("mining RPC failed: %s", reply.Error.Message)
	}
	if reply.Result == nil {
		return fmt.Errorf("missing mining RPC result")
	}
	return nil
}

func Stop(pea types.Pea) {
	r := rq.Post(ORCHESTRATOR_BASE + "/stop/" + pea.Id)
	req, err := r.ParseRequest()
	if err != nil {
		return
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return
	}
	defer res.Body.Close()
}
