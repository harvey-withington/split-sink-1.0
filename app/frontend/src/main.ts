import { mount } from 'svelte'
import './app.css'
import App from './App.svelte'
import { followTheme } from './lib/theme.svelte'

const target = document.getElementById('app')
if (!target) throw new Error('#app missing')

followTheme()

export default mount(App, { target })
