import { Link } from "@tanstack/react-router"

export function TagLinks({ tags }: { tags: string[] }) {
  if (tags.length === 0) return null
  return (
    <ul aria-label="Etichette" className="flex flex-wrap gap-2">
      {tags.map((tag) => (
        <li key={tag}>
          <Link to="/journal" search={{ tag }}
            className="relative inline-flex min-h-7 items-center rounded-md bg-secondary px-2.5 text-xs font-medium wrap-anywhere text-secondary-foreground outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring">
            {tag}
          </Link>
        </li>
      ))}
    </ul>
  )
}
