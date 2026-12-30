import { canSignIn, signIn, useLogin } from '../login';

// What the lobby shows until the player has signed in
const SignInCard = () => {
  const { reason } = useLogin();
  const isPossible = canSignIn();
  return (
    <section className="option-card sign-in-card" aria-label="Sign in">
      {reason && <div className="error" role="status">{reason}</div>}
      {!isPossible && (
        <div className="error">
          The browser allows no sign-in here, because the page is on http and not on localhost. Open it on https
        </div>
      )}
      <button type="button" className="btn" disabled={!isPossible} onClick={() => signIn()}>Sign in</button>
    </section>
  );
};

export default SignInCard;
