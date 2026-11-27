import { useState } from 'react';
import { fetchAccount, shortenSessionId } from '../lib/session';

const LoginlessSession = ({ account, onResetSession }) => {
  const [resetting, setResetting] = useState(false);

  const handleReset = async (e) => {
    e.preventDefault();
    setResetting(true);
    try {
      await onResetSession();
    } finally {
      setResetting(false);
    }
  };

  return (
    <form style={{ height: '100%' }} onSubmit={handleReset}>
      <div style={{ padding: '1.5em' }}>
        <div className='input-group'>
          <span>Hi {account.name || 'player'}</span>
          {account.accessToken ? (
            <small>Session {shortenSessionId(account.accessToken)}</small>
          ) : (
            <small>Session not established</small>
          )}
        </div>
      </div>
      <input
        type='submit'
        value={resetting ? 'Resetting...' : 'New Session'}
        disabled={resetting}
      />
    </form>
  );
};

const Authentication = ({ account, setAccount, loginless, onResetSession }) => {
  const [error, setError] = useState('');

  const handleSubmit = async (e) => {
    e.preventDefault();
    setError('');

    if (account.name) {
      setAccount((_x) => ({}));
      return;
    }

    const accessToken = e.target[0].value;
    if (!accessToken?.trim()) {
      setError('Access Token cannot be empty');
      return;
    }
    const _account = await fetchAccount(accessToken);

    if (_account) {
      setAccount((_x) => ({
        name: _account.name,
        accessToken: accessToken,
      }));
    } else {
      setError('Authentication failed');
    }
  };

  if (loginless) {
    return <LoginlessSession account={account} onResetSession={onResetSession} />;
  }

  if (!account.name) {
    return (
      <form style={{ height: '100%' }} onSubmit={handleSubmit}>
        <div style={{ padding: '1.5em' }}>
          <div className='input-group'>
            <label htmlFor='accessToken'>Access Token</label>
            <input name='accessToken' placeholder='...' required />
          </div>
          {error && (
            <div className='error' style={{ color: 'red', marginTop: '1em' }}>
              {error}
            </div>
          )}
        </div>
        <input type='submit' value='Log In' />
      </form>
    );
  } else {
    return (
      <form style={{ height: '100%' }} onSubmit={handleSubmit}>
        <div style={{ padding: '1.5em' }}>
          <div className='input-group'>
            <span>Hi {account.name}</span>
          </div>
        </div>
        <input type='submit' value='Log Out' />
      </form>
    );
  }
};

export default Authentication;
