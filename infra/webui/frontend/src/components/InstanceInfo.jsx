import { FastForwardIcon } from '@phosphor-icons/react/dist/csr/FastForward';
import { useCallback, useState } from 'react';
import { apiClient } from '../lib/api';
import { copyToClipboard } from '../lib/clipboard';
import Notification from './Notification';
import TimeTravelControl, { formatOption } from './TimeTravelControl';

const BASE_RPC_URL = import.meta.env.VITE_RPC_BASE_URL ?? `http://${window.location.host}`;

const InstanceInfo = ({ accessToken, instance, setInstance }) => {
  const [selectedChainIndex, setSelectedChainIndex] = useState(0);
  const [timeTravelPending, setTimeTravelPending] = useState(false);
  const [timeTravelError, setTimeTravelError] = useState('');
  const [toast, setToast] = useState({ message: '', id: 0 });
  const closeToast = useCallback(() => setToast((current) => ({ ...current, message: '' })), []);

  const isMultiChain = instance.chains && instance.chains.length > 1;

  const currentChain = isMultiChain ? instance.chains[selectedChainIndex] : null;

  const rpcUrl = currentChain?.rpc ?? `${BASE_RPC_URL}/eth/${instance.id ?? ''}`;
  const setupAddress = currentChain?.setup_address ?? instance.setup_address ?? '';
  const playerPrivateKey = instance.player_private_key ?? '';
  const { rewinds = [], fastforward = ['1x'], skips = [] } = instance.timeTravel ?? {};
  const showFastForward = fastforward.some((speed) => speed !== '1x');
  const hasTimeTravel =
    !!instance.id && (rewinds.length > 0 || showFastForward || skips.length > 0);

  const handleTimeTravel = async (action, value) => {
    if (!instance.id || timeTravelPending || !value) return;
    const id = instance.id;
    setTimeTravelPending(true);
    try {
      const { data } = await apiClient.post(
        '/time_travel',
        { instance_id: id, action, value },
        { headers: { Token: accessToken } },
      );
      if (data.error) {
        setTimeTravelError(data.error);
      } else {
        if (action === 'fastforward') {
          setInstance((current) =>
            current.id === id ? { ...current, fastforward: value } : current,
          );
        }
        const amount = formatOption(value).toLowerCase();
        const message =
          action === 'skip'
            ? `Skipped ${amount}!`
            : action === 'rewind'
              ? `Rewound ${amount}!`
              : `Fast-forward set to ${value}!`;
        setToast((current) => ({ message, id: current.id + 1 }));
      }
    } catch {
      setTimeTravelError('Time travel request failed');
    } finally {
      setTimeTravelPending(false);
    }
  };

  return (
    <div className='instance_container' disabled={!instance.id}>
      <div className='instance_header'>
        <span>Instance Information</span>
        {isMultiChain && (
          <select
            value={selectedChainIndex}
            onChange={(e) => setSelectedChainIndex(Number(e.target.value))}
          >
            {instance.chains.map((chain, i) => (
              <option key={chain.chainId} value={i}>
                {chain.name || `Chain ${chain.chainId}`}
              </option>
            ))}
          </select>
        )}
      </div>
      <div className='instance_body_container'>
        <div className='instance_body'>
          <label htmlFor='rpcUrl'>RPC</label>
          <div>
            <input value={rpcUrl} disabled={true} />
            <input type='submit' value='Copy' onClick={() => copyToClipboard(rpcUrl)} />
          </div>
          <label htmlFor='setupAddress'>Setup Address</label>
          <div>
            <input value={setupAddress} disabled={true} />
            <input type='submit' value='Copy' onClick={() => copyToClipboard(setupAddress)} />
          </div>
          <label htmlFor='privateKey'>Player Private Key</label>
          <div>
            <input value={playerPrivateKey} disabled={true} />
            <input type='submit' value='Copy' onClick={() => copyToClipboard(playerPrivateKey)} />
          </div>
        </div>
      </div>
      {hasTimeTravel && (
        <div className='time_travel_controls'>
          {rewinds.length > 0 && (
            <TimeTravelControl
              label='Rewind'
              options={rewinds}
              disabled={timeTravelPending}
              onChange={(value) => handleTimeTravel('rewind', value)}
            />
          )}
          {showFastForward && (
            <TimeTravelControl
              label='Fast-forward'
              icon={<FastForwardIcon size={20} />}
              options={fastforward}
              value={instance.fastforward ?? '1x'}
              disabled={timeTravelPending}
              onChange={(value) => handleTimeTravel('fastforward', value)}
            />
          )}
          {skips.length > 0 && (
            <TimeTravelControl
              label='Skip'
              options={skips}
              disabled={timeTravelPending}
              onChange={(value) => handleTimeTravel('skip', value)}
            />
          )}
        </div>
      )}
      <div className='instance_body_disabled'>
        <span>Instance not started</span>
      </div>
      <Notification key={toast.id} message={toast.message} toast onClose={closeToast} />
      <Notification
        message={timeTravelError}
        isFlag={false}
        onClose={() => setTimeTravelError('')}
      />
    </div>
  );
};

export default InstanceInfo;
