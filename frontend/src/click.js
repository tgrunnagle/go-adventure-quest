// The handler of a click on a button of the game page. A clicked button keeps the focus, and Space, a key of the game,
// would press it again
export const click = (action) => (event) => {
  event.currentTarget.blur();
  action();
};
