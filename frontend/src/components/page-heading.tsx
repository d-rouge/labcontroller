import { useEffect, type ReactNode } from "react"

// Client-side navigation does not announce the new page, so the heading takes the focus and names the document.
function focusOnMount(heading: HTMLHeadingElement | null) {
  heading?.focus({ preventScroll: true })
}

export function PageHeading({ title, children }: { title: string; children?: ReactNode }) {
  useEffect(() => {
    document.title = `${title} · LabController`
    return () => { document.title = "LabController" }
  }, [title])
  return (
    <div className="flex flex-wrap items-center justify-between gap-4">
      <h1 ref={focusOnMount} tabIndex={-1} className="min-w-0 text-3xl font-semibold tracking-[-0.05em] wrap-anywhere outline-none md:text-4xl">
        {title}
      </h1>
      {children}
    </div>
  )
}
