'use client'

import { useRef, useState, type CSSProperties, type PointerEvent } from 'react'
import styles from './item.module.css'

type Side = 'front' | 'back'

type Turn = 'untouched' | Side

const sideShown = (turn: Turn): Side => (turn === 'back' ? 'back' : 'front')

const otherSide = (side: Side): Side => (side === 'front' ? 'back' : 'front')

const edges = ['right', 'left', 'top', 'bottom'] as const

const leansWith = (event: PointerEvent) => event.pointerType !== 'touch'

const leanToward = (sleeve: HTMLElement, event: PointerEvent<HTMLElement>) => {
  const reach = event.currentTarget.getBoundingClientRect()
  const across = (event.clientX - reach.left) / reach.width - 0.5
  const down = (event.clientY - reach.top) / reach.height - 0.5
  sleeve.style.setProperty('--across', across.toFixed(3))
  sleeve.style.setProperty('--down', down.toFixed(3))
}

const settle = (sleeve: HTMLElement) => {
  sleeve.style.removeProperty('--across')
  sleeve.style.removeProperty('--down')
}

const Face = ({ side, src }: { side: Side; src: string }) => (
  <span className={`${styles.face} ${styles[side]}`}>
    <img alt="" src={src} />
    <span className={styles.bakedLight} />
    <span className={styles.gloss} />
    <span className={styles.shade} />
  </span>
)

export const TurningSleeve = ({ front, back }: { front: string; back: string }) => {
  const sleeve = useRef<HTMLDivElement>(null)
  const [turn, setTurn] = useState<Turn>('untouched')
  const side = sideShown(turn)
  const show = (to: Side) => () => {
    if (to !== side) setTurn(to)
  }
  const edgeStyle: CSSProperties = { backgroundImage: `url(${front})` }

  return (
    <div className={styles.sleeve} data-turn={turn} ref={sleeve}>
      <div
        className={styles.reach}
        onPointerMove={(event) => {
          if (sleeve.current && leansWith(event)) leanToward(sleeve.current, event)
        }}
        onPointerLeave={() => {
          if (sleeve.current) settle(sleeve.current)
        }}
      >
        <button
          type="button"
          className={styles.stage}
          aria-label="Turn the sleeve over"
          onClick={() => setTurn(otherSide(side))}
        >
          <span className={styles.lean}>
            <span className={styles.turning}>
              <Face side="front" src={front} />
              <Face side="back" src={back} />
              {edges.map((edge) => (
                <span key={edge} className={styles.edge} data-side={edge} style={edgeStyle} />
              ))}
            </span>
          </span>
        </button>
      </div>
      <div className={styles.sides}>
        {(['front', 'back'] as const).map((thumb) => (
          <button
            key={thumb}
            type="button"
            aria-label={thumb === 'front' ? 'Front of the sleeve' : 'Back of the sleeve'}
            aria-pressed={side === thumb}
            onClick={show(thumb)}
          >
            <img alt="" src={thumb === 'front' ? front : back} />
          </button>
        ))}
      </div>
    </div>
  )
}
