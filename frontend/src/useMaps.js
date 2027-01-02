import { useEffect, useState } from 'react';
import { getMaps } from './Api';

export const RETRY_MS = 5000;

// The maps of the server, or null before they are known. It reads them once, as soon as they are needed, and tries again
// until that works
export const useMaps = (isNeeded) => {
  const [maps, setMaps] = useState(null);
  const isMissing = isNeeded && !maps;

  useEffect(() => {
    if (!isMissing) return undefined;
    let isOver = false;
    let timer;
    const read = async () => {
      try {
        const answer = await getMaps();
        if (!isOver) setMaps(answer);
      } catch (error) {
        console.error('The maps cannot be read:', error);
        if (!isOver) timer = setTimeout(read, RETRY_MS);
      }
    };
    read();
    return () => {
      isOver = true;
      clearTimeout(timer);
    };
  }, [isMissing]);

  return maps;
};
