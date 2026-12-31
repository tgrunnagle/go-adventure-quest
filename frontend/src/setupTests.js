// Runs before each file of React tests (`task fe:test:react`): the matchers of jest-dom, and what jsdom lacks
import '@testing-library/jest-dom';
import { TextDecoder, TextEncoder } from 'util';

// react-router needs them when it loads
Object.assign(global, { TextDecoder, TextEncoder });
