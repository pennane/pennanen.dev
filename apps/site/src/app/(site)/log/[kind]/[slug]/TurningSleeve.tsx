'use client'

import Image from 'next/image'
import { useState } from 'react'
import styles from './item.module.css'

type Side = 'front' | 'back'

const SLEEVE_SIZE = 800

const otherSide = (side: Side): Side => (side === 'front' ? 'back' : 'front')

export const TurningSleeve = ({ front, back }: { front: string; back: string }) => {
  const [side, setSide] = useState<Side>('front')
  return (
    <button
      type="button"
      className={styles.sleeve}
      data-side={side}
      aria-label="Turn the sleeve over"
      onClick={() => setSide(otherSide)}
    >
      <span className={styles.turning}>
        <Image
          className={styles.face}
          alt=""
          src={front}
          width={SLEEVE_SIZE}
          height={SLEEVE_SIZE}
          unoptimized
          priority
        />
        <Image
          className={`${styles.face} ${styles.back}`}
          alt=""
          src={back}
          width={SLEEVE_SIZE}
          height={SLEEVE_SIZE}
          unoptimized
          priority
        />
      </span>
      <span className={styles.shadow} aria-hidden />
    </button>
  )
}
