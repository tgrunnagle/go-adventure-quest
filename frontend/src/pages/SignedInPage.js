import { useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { finishSignIn, isLoginOn } from '../login';

// Where the login provider returns to. It goes on to where the player was at once
const SignedInPage = () => {
  const navigate = useNavigate();
  useEffect(() => {
    let isGone = false;
    const goOn = async () => {
      const url = isLoginOn ? await finishSignIn() : '/';
      // In place of this address, which works once
      if (!isGone) navigate(url, { replace: true });
    };
    goOn();
    return () => { isGone = true; };
  }, [navigate]);
  return <p className="signing-in" role="status">Signing in...</p>;
};

export default SignedInPage;
