import Markdown from "react-markdown"
import type { Components } from "react-markdown"
import remarkGfm from "remark-gfm"

/** Markdown as text: no images, and no HTML. */
export function Prose({
  children,
  components,
}: {
  children: string
  components?: Components
}) {
  return (
    <div className="space-y-3 py-1 leading-relaxed [&_:is(h1,h2,h3,h4,h5,h6)]:font-semibold [&_:is(li,ul_ul)]:mt-1 [&_:is(th,td)]:border [&_:is(th,td)]:px-2 [&_:is(th,td)]:py-1 [&_:is(th,td)]:text-left [&_li]:pl-1 [&_ol]:list-decimal [&_ol]:pl-5 [&_table]:block [&_table]:overflow-x-auto [&_ul]:list-disc [&_ul]:pl-5">
      <Markdown
        remarkPlugins={[remarkGfm]}
        disallowedElements={["img"]}
        components={components}
      >
        {children}
      </Markdown>
    </div>
  )
}
