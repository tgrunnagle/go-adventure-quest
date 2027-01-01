import { canSignIn, INSECURE_TEXT, signIn, useLogin } from '../login';

// What the lobby shows until the player has signed in
const SignInCard = () => {
  const { reason } = useLogin();
  const isPossible = canSignIn();
  return (
    <section className="option-card sign-in-card" aria-label="Sign in">
      {reason && <div className="error" role="status">{reason}</div>}
      {!isPossible && <div className="error">{INSECURE_TEXT}</div>}
      <button type="button" className="btn main-button" disabled={!isPossible} onClick={() => signIn()}>Sign in</button>
    </section>
  );
};

export default SignInCard;
