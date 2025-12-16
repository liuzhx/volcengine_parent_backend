import App from './App.vue'
import { createApp as create } from 'vue'

export function createApp() {
  const app = create(App)
  return { app }
}
