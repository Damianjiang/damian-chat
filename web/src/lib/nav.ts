import { useRouter } from 'vue-router'

export function useSmartBack () {
  const router = useRouter()
  return function smartBack (fallback: { name?: string, path?: string }) {
    if (window.history.length > 1 && window.history.state?.back) {
      router.back()
      return
    }
    void router.replace(fallback)
  }
}
