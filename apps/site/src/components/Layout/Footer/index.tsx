import Link from 'next/link'
import styles from './footer.module.css'
const Footer = () => {
  return (
    <footer className={styles.footer}>
      <p>&copy; 2018 – {new Date().getFullYear()} Arttu Pennanen</p>
      <Link href="/privacy" className={styles.privacy}>
        privacy
      </Link>
    </footer>
  )
}

export default Footer
