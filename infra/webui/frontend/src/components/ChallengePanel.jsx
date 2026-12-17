import { FastForwardIcon } from '@phosphor-icons/react/dist/csr/FastForward';
import { useEffect, useState } from 'react';
import { apiClient } from '../lib/api';
import { copyToClipboard } from '../lib/clipboard';
import Markdown from './Markdown';
import Notification from './Notification';
import TimeTravelControl from './TimeTravelControl';

const ChallengePanel = ({
  account,
  instance,
  setInstance,
  setFlag,
  loginless = false,
  sessionPending = false,
}) => {
  const [challengeHash, setChallenge] = useState('');
  const [readme, setReadme] = useState('');
  const [challenges, setChallenges] = useState([]);
  const [readmes, setReadmes] = useState([]);
  const [timeTravels, setTimeTravels] = useState({});
  const [timeTravelPending, setTimeTravelPending] = useState(false);
  const [notification, setNotification] = useState({ message: '', isFlag: false });

  useEffect(() => {
    (async () => {
      const res = await apiClient.get('/challenges');
      const data = res.data;
      if (data.error) {
        console.error(data);
        return;
      }

      setChallenges(data.challenges);
      setReadmes(data.readmes);
      setTimeTravels(data.time_travel ?? {});

      setChallenge(data.challenges[0]);
      setReadme(data.readmes[0]);
    })();
  }, []);

  const { rewinds = [], fastforward = ['1x'], skips = [] } = timeTravels[challengeHash] ?? {};
  const showFastForward = fastforward.some((speed) => speed !== '1x');
  const hasTimeTravel = rewinds.length > 0 || showFastForward || skips.length > 0;
  const timeTravelDisabled = !instance.id || timeTravelPending;

  if (!account.name) {
    return (
      <div className='challenge_panel unauthorized'>
        <span>
          {loginless || sessionPending ? 'Starting your session...' : 'Please log in first'}
        </span>
      </div>
    );
  }

  const onChallengeChange = async (e) => {
    setChallenge(e.target.value);

    for (let i = 0; i < challenges.length; i++) {
      if (challenges[i] === e.target.value) {
        setReadme(readmes[i]);
        break;
      }
    }
  };

  const handleStart = async (_e) => {
    setInstance((_x) => ({
      starting: true,
    }));
    try {
      const res = await apiClient.post('/create', undefined, {
        headers: {
          Token: account.accessToken,
          Challenge: challengeHash,
        },
      });

      const data = res.data;
      if (data.error) {
        setNotification({ message: data.error, isFlag: false });
        setInstance({});
        return;
      }
      setInstance((x) => ({
        ...x,
        starting: false,
        id: data.id,
        setup_address: data.setup_address,
        player_private_key: `0x${data.player_private_key}`,
        chains: data.chains ?? [],
        fastforward: data.fastforward ?? '1x',
      }));
    } catch {
      setInstance((x) => ({
        ...x,
        starting: false,
      }));
    }
  };

  const handleStop = async (_e) => {
    if (!instance.id) return;
    setInstance((_x) => ({
      stopping: true,
    }));

    const _res = apiClient.post('/stop', undefined, {
      headers: {
        Token: account.accessToken,
      },
    });
    setInstance((_x) => ({}));
  };

  const handleFlag = async (_e) => {
    if (!instance.id) return;
    setInstance((x) => ({
      ...x,
      loading: true,
    }));

    const res = await apiClient.get('/flag', {
      headers: {
        Token: account.accessToken,
      },
    });
    const data = res.data;

    setInstance((x) => ({
      ...x,
      loading: false,
    }));

    if (data.error) {
      setNotification({
        message: data.error,
        isFlag: false,
      });
      return;
    }

    const flag = data.flag;
    setFlag(flag);

    setNotification({
      message: flag,
      isFlag: true,
    });
  };

  const handleTimeTravel = async (action, value) => {
    if (timeTravelDisabled || !value) return;
    const id = instance.id;
    setTimeTravelPending(true);
    try {
      const { data } = await apiClient.post(
        '/time_travel',
        { instance_id: id, action, value },
        { headers: { Token: account.accessToken } },
      );
      if (data.error) {
        setNotification({ message: data.error, isFlag: false });
      } else if (action === 'fastforward') {
        setInstance((current) =>
          current.id === id ? { ...current, fastforward: value } : current,
        );
      }
    } catch {
      setNotification({ message: 'Time travel request failed', isFlag: false });
    } finally {
      setTimeTravelPending(false);
    }
  };

  const handleCopyFlag = async () => {
    await copyToClipboard(notification.message);
  };

  const handleCloseNotification = () => {
    setNotification({ message: '', isFlag: false });
  };

  return (
    <>
      <div className='challenge_panel'>
        <div>
          <div>
            <select onChange={onChallengeChange} disabled={!!instance.id || !!instance.starting}>
              {challenges
                .filter((x) => x)
                .map((x) => (
                  <option key={x} value={x}>
                    {x}
                  </option>
                ))}
            </select>
          </div>
          {/* { !!(instance.id) ? <small>You already have a running instance</small> : null } */}
          <div className='challenge_readme'>
            <Markdown content={readme} />
          </div>
        </div>
        <div>
          <form className='control_panel' onSubmit={(e) => e.preventDefault()}>
            <input
              type='submit'
              value={instance.starting ? 'Starting...' : 'Start'}
              disabled={!!instance.id || !!instance.starting}
              onClick={handleStart}
            />
            <input
              type='submit'
              value={instance.stopping ? 'Stopping...' : 'Stop'}
              disabled={!instance.id || !!instance.stopping}
              onClick={handleStop}
            />
            <input
              type='submit'
              value={instance.loading ? 'Fetching...' : 'Flag'}
              disabled={!instance.id || !!instance.loading}
              onClick={handleFlag}
            />
            {hasTimeTravel && (
              <div className='time_travel_controls'>
                {rewinds.length > 0 && (
                  <TimeTravelControl
                    label='Rewind'
                    options={rewinds}
                    disabled={timeTravelDisabled}
                    onChange={(value) => handleTimeTravel('rewind', value)}
                  />
                )}
                {showFastForward && (
                  <TimeTravelControl
                    label='Fast-forward'
                    icon={<FastForwardIcon size={20} />}
                    options={fastforward}
                    value={instance.fastforward ?? '1x'}
                    disabled={timeTravelDisabled}
                    onChange={(value) => handleTimeTravel('fastforward', value)}
                  />
                )}
                {skips.length > 0 && (
                  <TimeTravelControl
                    label='Skip'
                    options={skips}
                    disabled={timeTravelDisabled}
                    onChange={(value) => handleTimeTravel('skip', value)}
                  />
                )}
              </div>
            )}
          </form>
        </div>
      </div>
      <Notification
        message={notification.message}
        isFlag={notification.isFlag}
        onClose={handleCloseNotification}
        onCopy={handleCopyFlag}
      />
    </>
  );
};

export default ChallengePanel;
