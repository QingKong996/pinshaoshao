import { useEffect } from "react"
import { useNavigate } from "react-router"
import { onUnauthorized } from "@/shared/api/client"

export function useSessionExpiry(expireSession: (token: string) => boolean, signInPath: string) {
  const navigate = useNavigate()

  useEffect(() => {
    return onUnauthorized((token) => {
      if (expireSession(token)) {
        navigate(signInPath, { replace: true })
      }
    })
  }, [expireSession, navigate, signInPath])
}
