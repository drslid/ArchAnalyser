import { ShieldCheck, Network } from 'lucide-react'
import { iconFor } from './icons'

/** AWS icon of a resource type, drawn at a fixed size. */
export function TypeIcon({ type, sub, size = 32 }: { type: string; sub?: string; size?: number }) {
  const box = { width: size, height: size }
  if (type === 'ec2:security-group' || type === 'ec2:subnet')
    return (
      <span className="inline-flex shrink-0 items-center justify-center rounded-[22%] text-white" style={{ ...box, background: type === 'ec2:subnet' ? '#00a4a6' : '#dd344c' }} aria-hidden>
        {type === 'ec2:subnet' ? <Network size={size * 0.6} /> : <ShieldCheck size={size * 0.6} />}
      </span>
    )
  const icon = iconFor(type, sub)
  if (icon.square) return <img src={icon.url} alt="" draggable={false} className="shrink-0 rounded-[22%]" style={box} />
  return (
    <span className="inline-flex shrink-0 items-center justify-center rounded-[22%] bg-white ring-1 ring-black/10" style={box} aria-hidden>
      <img src={icon.url} alt="" draggable={false} style={{ width: size * 0.84, height: size * 0.84 }} />
    </span>
  )
}
