import { QueryClientProvider } from "@tanstack/react-query"
import { createRouter, RouterProvider } from "@tanstack/react-router"
import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { createQueryClient } from "@/features/auth/session"
import { routeTree } from "./routeTree.gen"
import "./index.css"

const queryClient = createQueryClient()
const router = createRouter({
  routeTree,
  context: { queryClient },
  // Trade IDs contain it.
  pathParamsAllowedCharacters: [":"],
})

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router
  }
}

const root = document.getElementById("root")
if (!root) throw new Error("Missing LabController root")

createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
)
