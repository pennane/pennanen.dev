'use client'

import Image from 'next/image'
import { useState } from 'react'
import type { SleeveSide, SleeveThumbs } from '../../../lib/log/types'
import { removeSleevePhoto, setSleevePhoto } from '../actions'
import styles from './editor.module.css'
import { MAX_IMAGE_BYTES, uploadedSleevePhoto } from './upload'

const THUMB_SIZE = 800

export const SleeveEditor = ({
  itemId,
  sides,
  initial,
  enqueue
}: {
  itemId: number
  sides: readonly SleeveSide[]
  initial: SleeveThumbs
  enqueue: (label: string, run: () => Promise<unknown>) => void
}) => {
  const [sleeve, setSleeve] = useState(initial)
  const [problem, setProblem] = useState<string>()

  const replace = (side: SleeveSide, file: File) => {
    if (file.size > MAX_IMAGE_BYTES) {
      setProblem(`${file.name} is over 10 MB`)
      return
    }
    setProblem(undefined)
    enqueue(`sleeve ${side}`, async () =>
      setSleeve(await setSleevePhoto(itemId, side, await uploadedSleevePhoto(file)))
    )
  }

  const remove = (side: SleeveSide) =>
    enqueue(`sleeve ${side} removed`, async () => setSleeve(await removeSleevePhoto(itemId, side)))

  return (
    <>
      <div className={styles.sleeve}>
        {sides.map((side) => (
          <figure key={side} className={styles.sleeveSide}>
            {sleeve[side] ? (
              <Image
                src={sleeve[side]}
                alt={side}
                width={THUMB_SIZE}
                height={THUMB_SIZE}
                unoptimized
              />
            ) : (
              <span className={styles.sleeveEmpty}>no {side}</span>
            )}
            <figcaption>
              <label className={styles.quiet}>
                {sleeve[side] ? 'replace' : 'add'}
                <input
                  type="file"
                  accept="image/jpeg,image/png,image/webp,image/gif"
                  hidden
                  onChange={(event) => {
                    const file = event.target.files?.[0]
                    event.target.value = ''
                    if (file) replace(side, file)
                  }}
                />
              </label>
              {sleeve[side] && (
                <button type="button" className={styles.quiet} onClick={() => remove(side)}>
                  remove
                </button>
              )}
            </figcaption>
          </figure>
        ))}
      </div>
      {problem && <p className={styles.problem}>{problem}</p>}
    </>
  )
}
