import { createFileRoute } from "@tanstack/react-router"
import { LoginScreen } from "@/features/auth/login-screen"

export const Route = createFileRoute("/login")({
  validateSearch: (search: Record<string, unknown>): { result?: "expired" } =>
    search.result === "expired" ? { result: "expired" } : {},
  component: LoginPage,
})

function LoginPage() {
  const { result } = Route.useSearch()
  const navigate = Route.useNavigate()
  return <LoginScreen expired={result === "expired"} onAuthenticated={() => void navigate({ to: "/dashboard", reloadDocument: true })} />
}
