window.goatcounter = { path: (path) => location.host + path }

const counter = document.createElement('script')
counter.async = true
counter.dataset.goatcounter = 'https://stats.pennanen.dev/count'
counter.src = 'https://stats.pennanen.dev/count.js'
document.head.append(counter)
