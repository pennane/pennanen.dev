'use client'

import { useState } from 'react'
import styles from './item.module.css'

type Side = 'front' | 'back'

const otherSide = (side: Side): Side => (side === 'front' ? 'back' : 'front')

export const TurningSleeve = ({ front, back }: { front: string; back: string }) => {
  const [side, setSide] = useState<Side>('front')
  return (
    <div className={styles.sleeve} data-side={side}>
      <span className={styles.turning}>
        <img className={styles.face} alt="" src={front} />
        <img className={`${styles.face} ${styles.back}`} alt="" src={back} loading="lazy" />
      </span>
      <span className={styles.shadow} aria-hidden />
      <button
        type="button"
        className={styles.flip}
        aria-label="Turn the sleeve over"
        onClick={() => setSide(otherSide)}
      />
    </div>
  )
}
