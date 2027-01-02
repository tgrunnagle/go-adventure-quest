import axios from 'axios';
import { endLogin, freshToken, isLoginOn, renew } from './login';

export const api = axios.create({
  baseURL: window.APP_CONFIG?.BACKEND_API_URL || 'http://localhost:4000',
  timeout: 5000,
  headers: {
    'Content-Type': 'application/json'
  }
});

// With login each request has the access token of the account. One that the server refuses is sent once more with a new
// token. Both can fail with a LoginError
if (isLoginOn) {
  api.interceptors.request.use(async (config) => {
    config.headers.Authorization = `Bearer ${await freshToken()}`;
    return config;
  });
  api.interceptors.response.use(undefined, async (error) => {
    if (error.response?.data?.reason !== 'login_required') throw error;
    if (error.config.isSentAgain) throw await endLogin();
    await renew();
    return api.request({ ...error.config, isSentAgain: true });
  });
}

export const createGame = async ({ playerName, roomName }) => {
  const response = await api.post('/api/createGame', {
    playerName,
    roomName
  });
  return response.data;
};

export const joinGame = async ({ playerName, roomCode, roomPassword }) => {
  const response = await api.post('/api/joinGame', {
    playerName,
    roomCode,
    roomPassword
  });
  return response.data;
};

// The maps of the server, in the order of the zones, each with its fires: [{ type, name, fires: [{ id, name }] }]
export const getMaps = async () => {
  const response = await api.get('/api/maps');
  if (!Array.isArray(response.data.maps)) throw new Error('The list of maps is missing');
  return response.data.maps;
};

// Adding a bot may take the backend 12 s, longer than the client's usual timeout
export const ADD_BOT_TIMEOUT_MS = 15000;

const botsPath = (roomId) => `/api/rooms/${encodeURIComponent(roomId)}/bots`;
const withToken = (playerToken) => ({ headers: { 'X-Player-Token': playerToken } });

// The bots of a room, in the order they were added: [{ botId, playerName }]. Any player or
// spectator of the room may ask
export const listBots = async (roomId, playerToken) => {
  const response = await api.get(botsPath(roomId), withToken(playerToken));
  if (!Array.isArray(response.data.bots)) throw new Error('The list of bots is missing');
  return response.data.bots;
};

// Only the game master may add and remove bots. difficulty is 'easy', 'medium' or 'hard', and the
// bot joins as playerName with the difficulty's mark, as "Bot 1 (H)"
export const addBot = async (roomId, playerToken, { difficulty, playerName }) => {
  const response = await api.post(botsPath(roomId), { difficulty, playerName },
    { ...withToken(playerToken), timeout: ADD_BOT_TIMEOUT_MS });
  return response.data;
};

export const removeBot = async (roomId, playerToken, botId) => {
  const response = await api.delete(`${botsPath(roomId)}/${encodeURIComponent(botId)}`, withToken(playerToken));
  return response.data;
};

// Only the game master may change the room's settings, which are its name: { roomName }
export const changeSettings = async (roomId, playerToken, settings) => {
  const response = await api.put(`/api/rooms/${encodeURIComponent(roomId)}/settings`, settings, withToken(playerToken));
  return response.data;
};
