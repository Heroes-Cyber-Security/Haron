import { useCallback, useEffect, useState } from 'react';

import Authentication from './components/Authentication';
import ChallengePanel from './components/ChallengePanel';
import InstanceInfo from './components/InstanceInfo';
import { apiClient } from './lib/api';
import { ensureSessionId, fetchAccount, fetchAuthConfig, resetSessionId } from './lib/session';

const App = () => {
  const [account, setAccount] = useState({ name: '', accessToken: '' });
  const [instance, setInstance] = useState({ id: '', chains: [] });
  const [_flag, setFlag] = useState('');
  const [authConfig, setAuthConfig] = useState({ loginless: false, platform: '' });
  const [sessionPending, setSessionPending] = useState(false);

  useEffect(() => {
    if (account.name === undefined) setInstance({});
  }, [account]);

  // In loginless mode the browser is the identity provider, so the session id
  // is created once and reused until the player asks for a new one.
  useEffect(() => {
    let cancelled = false;

    (async () => {
      const config = await fetchAuthConfig();
      if (cancelled) return;

      setAuthConfig(config);
      if (!config.loginless) return;

      setSessionPending(true);

      let sessionId = ensureSessionId();
      let player = await fetchAccount(sessionId);

      // A stored id can outlive the deployment it was created for, so a
      // rejected id is replaced instead of locking the player out.
      if (!player) {
        sessionId = resetSessionId();
        player = await fetchAccount(sessionId);
      }

      if (cancelled) return;

      setSessionPending(false);
      if (!player) return;

      setAccount({ name: player.name, accessToken: sessionId, loginless: true });
    })();

    return () => {
      cancelled = true;
    };
  }, []);

  const handleResetSession = useCallback(async () => {
    const previousToken = account.accessToken;

    // The instance is keyed by the session id, so it has to be torn down with
    // the old one before the new id can claim a fresh instance.
    if (instance.id && previousToken) {
      try {
        await apiClient.post('/stop', undefined, { headers: { Token: previousToken } });
      } catch {
        // The instance may already be gone. The new session is what matters.
      }
    }

    setInstance({});
    setFlag('');
    setSessionPending(true);

    const sessionId = resetSessionId();
    const player = await fetchAccount(sessionId);

    setSessionPending(false);

    if (!player) {
      setAccount({ name: '', accessToken: '', loginless: true });
      return;
    }

    setAccount({ name: player.name, accessToken: sessionId, loginless: true });
  }, [account.accessToken, instance.id]);

  return (
    <div className='app'>
      <div className='launcher'>
        <div className='div1' style={{ padding: '0' }}>
          <ChallengePanel
            account={account}
            instance={instance}
            setInstance={setInstance}
            setFlag={setFlag}
            loginless={authConfig.loginless}
            sessionPending={sessionPending}
          />
        </div>
        <div className='div2'></div>
        <div className='div3' style={{ padding: '0' }}>
          <InstanceInfo
            accessToken={account.accessToken}
            instance={instance}
            setInstance={setInstance}
          />
        </div>
        <div className='div4' style={{ padding: '0' }}>
          <Authentication
            account={account}
            setAccount={setAccount}
            loginless={authConfig.loginless}
            onResetSession={handleResetSession}
          />
        </div>
      </div>
    </div>
  );
};

export default App;
