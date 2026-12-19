class SoundEngine {
  private ctx: AudioContext | null = null

  private ensureCtx(): AudioContext | null {
    if (typeof window === 'undefined') return null
    if (!this.ctx) {
      const AC = window.AudioContext || (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext
      if (!AC) return null
      this.ctx = new AC()
    }
    if (this.ctx.state === 'suspended') {
      void this.ctx.resume()
    }
    return this.ctx
  }

  private tone(freq: number, endFreq: number, duration: number, type: OscillatorType, volume: number, delay = 0) {
    const ctx = this.ensureCtx()
    if (!ctx || volume <= 0) return
    const now = ctx.currentTime + delay
    const osc = ctx.createOscillator()
    const gain = ctx.createGain()
    osc.type = type
    osc.frequency.setValueAtTime(freq, now)
    osc.frequency.exponentialRampToValueAtTime(Math.max(20, endFreq), now + duration)
    gain.gain.setValueAtTime(0.001, now)
    gain.gain.linearRampToValueAtTime(Math.min(0.45, volume * 0.25), now + 0.015)
    gain.gain.exponentialRampToValueAtTime(0.001, now + duration)
    osc.connect(gain)
    gain.connect(ctx.destination)
    osc.start(now)
    osc.stop(now + duration + 0.02)
  }

  playSignup(vol: number) {
    this.tone(520, 740, 0.12, 'triangle', vol)
    this.tone(740, 980, 0.14, 'triangle', vol * 0.85, 0.07)
  }

  playSafe(eliminatedCount: number, vol: number) {
    const boost = Math.min(1.4, 1 + eliminatedCount / 80)
    this.tone(420, 620 * boost, 0.11, 'sine', vol)
    if (eliminatedCount >= 8) {
      this.tone(680, 880, 0.18, 'triangle', vol * 0.7, 0.06)
    }
  }

  playRadar(heat: string | undefined, vol: number) {
    if (heat === 'hot') {
      this.tone(920, 980, 0.08, 'square', vol * 0.65)
      this.tone(980, 1080, 0.08, 'square', vol * 0.65, 0.11)
    } else if (heat === 'warm') {
      this.tone(660, 720, 0.12, 'triangle', vol * 0.8)
    } else {
      this.tone(360, 320, 0.16, 'sine', vol * 0.7)
    }
  }

  playBoom(vol: number) {
    const ctx = this.ensureCtx()
    if (!ctx || vol <= 0) return
    // Sub bass impact
    this.tone(180, 32, 0.55, 'sawtooth', vol * 1.1)
    this.tone(110, 24, 0.7, 'triangle', vol * 1.2, 0.02)
    // Noise burst
    const len = Math.floor(ctx.sampleRate * 0.45)
    const buf = ctx.createBuffer(1, len, ctx.sampleRate)
    const data = buf.getChannelData(0)
    for (let i = 0; i < len; i++) {
      data[i] = (Math.random() * 2 - 1) * Math.exp(-i / (ctx.sampleRate * 0.14))
    }
    const noise = ctx.createBufferSource()
    noise.buffer = buf
    const filter = ctx.createBiquadFilter()
    filter.type = 'lowpass'
    filter.frequency.setValueAtTime(1400, ctx.currentTime)
    filter.frequency.exponentialRampToValueAtTime(160, ctx.currentTime + 0.42)
    const gain = ctx.createGain()
    gain.gain.setValueAtTime(Math.min(0.6, vol * 0.45), ctx.currentTime)
    gain.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + 0.45)
    noise.connect(filter)
    filter.connect(gain)
    gain.connect(ctx.destination)
    noise.start()
  }
}

export const soundEngine = new SoundEngine()
