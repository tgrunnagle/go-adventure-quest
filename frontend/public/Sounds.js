import { Constants } from './Constants.js';

const MUTED_STORAGE_KEY = 'adventure-quest.muted';

// Each sound is made of layers that start together or after `at` seconds. A
// layer glides from one frequency to another while it fades out: a tone of the
// given wave, or noise through a filter at that frequency.
export const SOUNDS = {
    // A twang and a rush of air
    shot: [
        { wave: 'triangle', from: 520, to: 170, sec: 0.25, gain: 0.6 },
        { noise: 'bandpass', from: 3000, to: 700, sec: 0.3, gain: 0.6 },
    ],
    // A quick rush of air
    swing: [
        { noise: 'bandpass', from: 900, to: 2400, sec: 0.12, gain: 0.35 },
    ],
    // A heavy rush of air that ends in a thud
    bash: [
        { noise: 'bandpass', from: 500, to: 1500, sec: 0.16, gain: 0.5 },
        { wave: 'square', from: 130, to: 50, sec: 0.22, gain: 0.4, at: 0.08 },
    ],
    // A rush of air that goes round: up, down and up
    whirl: [
        { noise: 'bandpass', from: 700, to: 2600, sec: 0.16, gain: 0.45 },
        { noise: 'bandpass', from: 2600, to: 800, sec: 0.16, gain: 0.45, at: 0.1 },
        { noise: 'bandpass', from: 800, to: 3000, sec: 0.2, gain: 0.4, at: 0.2 },
    ],
    // A deep twang and a long rush of air
    heavy: [
        { wave: 'triangle', from: 300, to: 80, sec: 0.4, gain: 0.75 },
        { noise: 'bandpass', from: 2200, to: 400, sec: 0.45, gain: 0.7 },
    ],
    // Three quick, light twangs
    volley: [
        { wave: 'triangle', from: 620, to: 260, sec: 0.14, gain: 0.45 },
        { wave: 'triangle', from: 700, to: 290, sec: 0.14, gain: 0.45, at: 0.05 },
        { wave: 'triangle', from: 780, to: 320, sec: 0.18, gain: 0.45, at: 0.1 },
        { noise: 'bandpass', from: 3400, to: 1000, sec: 0.25, gain: 0.5 },
    ],
    // A rough shout that rises and falls
    challenge: [
        { wave: 'sawtooth', from: 170, to: 290, sec: 0.25, gain: 0.45 },
        { wave: 'sawtooth', from: 290, to: 150, sec: 0.4, gain: 0.45, at: 0.15 },
        { noise: 'bandpass', from: 900, to: 500, sec: 0.5, gain: 0.35, at: 0.05 },
    ],
    // A spark and a short hiss
    firebolt: [
        { noise: 'bandpass', from: 1200, to: 3600, sec: 0.2, gain: 0.5 },
        { wave: 'sawtooth', from: 420, to: 180, sec: 0.16, gain: 0.25 },
    ],
    // A deep, long rush of fire
    fireball: [
        { noise: 'bandpass', from: 400, to: 1600, sec: 0.4, gain: 0.7 },
        { wave: 'sawtooth', from: 200, to: 90, sec: 0.35, gain: 0.35 },
    ],
    // A thud, and fire that rolls away
    explosion: [
        { wave: 'sine', from: 150, to: 38, sec: 0.4, gain: 0.75 },
        { noise: 'lowpass', from: 2600, to: 120, sec: 0.6, gain: 0.8 },
    ],
    // Glass that rings, and a cold breath
    icebolt: [
        { wave: 'triangle', from: 1900, to: 1300, sec: 0.2, gain: 0.35 },
        { noise: 'highpass', from: 2500, to: 5200, sec: 0.25, gain: 0.35 },
    ],
    // Ice that grows over the ground and cracks
    nova: [
        { noise: 'bandpass', from: 5000, to: 900, sec: 0.5, gain: 0.6 },
        { wave: 'triangle', from: 1500, to: 500, sec: 0.35, gain: 0.35 },
        { noise: 'highpass', from: 3000, to: 6000, sec: 0.08, gain: 0.5, at: 0.18 },
        { noise: 'highpass', from: 3500, to: 6500, sec: 0.08, gain: 0.4, at: 0.3 },
    ],
    // One sharp crack
    lightning: [
        { noise: 'highpass', from: 6000, to: 1200, sec: 0.12, gain: 0.7 },
        { wave: 'sawtooth', from: 1400, to: 90, sec: 0.18, gain: 0.35 },
    ],
    // Three cracks, one after the other, and thunder
    chain: [
        { noise: 'highpass', from: 6000, to: 1500, sec: 0.1, gain: 0.7 },
        { noise: 'highpass', from: 6500, to: 1800, sec: 0.1, gain: 0.6, at: 0.08 },
        { noise: 'highpass', from: 7000, to: 2000, sec: 0.1, gain: 0.5, at: 0.16 },
        { noise: 'lowpass', from: 900, to: 70, sec: 0.7, gain: 0.7, at: 0.05 },
    ],
    // Cloth that sweeps over the ground
    roll: [
        { noise: 'lowpass', from: 500, to: 1400, sec: 0.14, gain: 0.45 },
        { noise: 'lowpass', from: 1200, to: 200, sec: 0.24, gain: 0.45, at: 0.12 },
    ],
    // A short, dull blow
    hit: [
        { wave: 'square', from: 180, to: 80, sec: 0.12, gain: 0.35 },
        { noise: 'lowpass', from: 2000, to: 400, sec: 0.1, gain: 0.5 },
    ],
    // Wood and iron that hold
    block: [
        { wave: 'square', from: 320, to: 210, sec: 0.1, gain: 0.3 },
        { noise: 'bandpass', from: 1800, to: 900, sec: 0.12, gain: 0.5 },
    ],
    // A bright ring, higher than everything else
    parry: [
        { wave: 'triangle', from: 1760, to: 1720, sec: 0.45, gain: 0.5 },
        { wave: 'triangle', from: 2640, to: 2600, sec: 0.35, gain: 0.35, at: 0.03 },
        { noise: 'highpass', from: 5000, to: 3000, sec: 0.08, gain: 0.5 },
    ],
    // A crack, and something heavy that falls
    break: [
        { noise: 'highpass', from: 2500, to: 800, sec: 0.12, gain: 0.7 },
        { wave: 'sawtooth', from: 300, to: 55, sec: 0.4, gain: 0.45, at: 0.04 },
    ],
    // Somebody who reels
    stagger: [
        { wave: 'sine', from: 620, to: 400, sec: 0.18, gain: 0.3, at: 0.1 },
        { wave: 'sine', from: 520, to: 300, sec: 0.25, gain: 0.3, at: 0.28 },
    ],
    // Two warm, rising notes as a hero touches a new checkpoint
    checkpoint: [
        { wave: 'triangle', from: 440, to: 440, sec: 0.25, gain: 0.4 },
        { wave: 'triangle', from: 660, to: 660, sec: 0.45, gain: 0.4, at: 0.14 },
    ],
    // Three bright notes that climb as a hero gets a new level
    level: [
        { wave: 'triangle', from: 523, to: 523, sec: 0.2, gain: 0.4 },
        { wave: 'triangle', from: 659, to: 659, sec: 0.2, gain: 0.4, at: 0.12 },
        { wave: 'triangle', from: 1047, to: 1047, sec: 0.6, gain: 0.45, at: 0.24 },
    ],
    // A long, deep crash
    kill: [
        { wave: 'square', from: 240, to: 40, sec: 0.8, gain: 0.5 },
        { noise: 'lowpass', from: 4000, to: 150, sec: 0.9, gain: 0.9 },
    ],
};

// Heard only by the player who causes them
export const OWN_ONLY_SOUNDS = new Set(['checkpoint', 'level']);

// Plays the game's sounds with the Web Audio API. Silent, without errors, until
// unlock() is called from a click or a key, and in a browser without Web Audio.
export class SoundPlayer {
    constructor() {
        this.audioCtx = null;
        this.noiseBuffer = null;
        this.lastStartMs = {}; // by sound name
        this.muted = SoundPlayer.loadMuted();
    }

    // Browsers allow sound only after the user has clicked or pressed a key, so
    // this must be called from the handler of such an event
    unlock() {
        const AudioContext = window.AudioContext ?? window.webkitAudioContext;
        if (!AudioContext) return;
        try {
            this.audioCtx ??= new AudioContext();
        } catch {
            return; // no audio device, for example
        }
        // The browser may also suspend it later. A refusal leaves it suspended,
        // which play() checks.
        if (this.audioCtx.state !== 'running') this.audioCtx.resume().catch(() => {});
    }

    // Plays a sound by its name in SOUNDS, quieter if another player caused it
    play(name, isOwn) {
        // A suspended context would keep the sound and play it once resumed
        if (this.muted || this.audioCtx?.state !== 'running') return;

        const nowMs = performance.now();
        if (nowMs - this.lastStartMs[name] < Constants.SOUND_REPEAT_MS) return;
        this.lastStartMs[name] = nowMs;

        const volume = Constants.SOUND_VOLUME * (isOwn ? 1 : Constants.SOUND_OTHERS_VOLUME_RATIO);
        SOUNDS[name].forEach(layer => this.playLayer(layer, volume));
    }

    playLayer({ wave, noise, from, to, sec, gain, at = 0 }, volume) {
        const ctx = this.audioCtx;
        const start = ctx.currentTime + at;
        const end = start + sec;

        const envelope = ctx.createGain();
        envelope.gain.setValueAtTime(gain * volume, start);
        // An exponential ramp cannot reach 0
        envelope.gain.exponentialRampToValueAtTime(0.0001, end);
        envelope.connect(ctx.destination);

        let source;
        let frequency;
        if (noise) {
            source = ctx.createBufferSource();
            source.buffer = this.getNoiseBuffer();
            const filter = ctx.createBiquadFilter();
            filter.type = noise;
            frequency = filter.frequency;
            source.connect(filter);
            filter.connect(envelope);
        } else {
            source = ctx.createOscillator();
            source.type = wave;
            frequency = source.frequency;
            source.connect(envelope);
        }
        frequency.setValueAtTime(from, start);
        frequency.exponentialRampToValueAtTime(to, end);

        source.start(start);
        source.stop(end);
    }

    // One second of white noise, longer than any layer
    getNoiseBuffer() {
        if (!this.noiseBuffer) {
            const { sampleRate } = this.audioCtx;
            this.noiseBuffer = this.audioCtx.createBuffer(1, sampleRate, sampleRate);
            const samples = this.noiseBuffer.getChannelData(0);
            for (let i = 0; i < samples.length; i++) samples[i] = 2 * Math.random() - 1;
        }
        return this.noiseBuffer;
    }

    setMuted(muted) {
        this.muted = muted;
        try {
            window.localStorage.setItem(MUTED_STORAGE_KEY, String(muted));
        } catch {
            // Storage can be full or turned off: the choice then lasts until the page closes
        }
    }

    static loadMuted() {
        try {
            return window.localStorage.getItem(MUTED_STORAGE_KEY) === 'true';
        } catch {
            return false;
        }
    }
}
