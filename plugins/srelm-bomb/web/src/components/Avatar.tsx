import { useState } from 'react'

interface AvatarProps {
  name: string
  face?: string
  role?: 'host' | 'streamer' | 'viewer'
  size?: number
}

export function Avatar({ name, face, role = 'viewer', size = 28 }: AvatarProps) {
  const [failed, setFailed] = useState(false)
  const initial = (name || '?').trim().slice(0, 1).toUpperCase()
  const showImg = Boolean(face && !failed)

  return (
    <span
      className={`bomb-avatar role-${role}`}
      style={{ width: size, height: size, fontSize: Math.max(11, Math.round(size * 0.44)) }}
      title={name}
    >
      {showImg ? (
        <img src={face} alt={name} onError={() => setFailed(true)} />
      ) : (
        <span>{initial}</span>
      )}
    </span>
  )
}
