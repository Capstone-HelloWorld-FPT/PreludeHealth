// Builds the page that lists every API of the contract, for people. Tools should read /openapi.json.
import { resolve, sample } from "./server.mjs"

const escapeHtml = (value) => String(value).replace(/[&<>"]/g, (char) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[char])

function typeOf(contract, schema) {
  if (schema.$ref) return schema.$ref.split("/").at(-1)
  if (schema.anyOf) return schema.anyOf.map((option) => typeOf(contract, option)).join(" | ")
  if (schema.enum) return schema.enum.map((value) => JSON.stringify(value)).join(" | ")
  if (schema.type === "array") return `[${typeOf(contract, schema.items)}]`
  return [schema.type ?? "any"].flat().join(" | ") + (schema.format ? ` (${schema.format})` : "")
}

function fieldRows(contract, schema) {
  const { properties = {}, required = [] } = resolve(contract, schema)
  return Object.entries(properties)
    .map(([name, field]) => `<tr><td><code>${name}</code></td><td>${escapeHtml(typeOf(contract, field))}</td><td>${required.includes(name) ? "bắt buộc" : ""}</td></tr>`)
    .join("")
}

function operationHtml(contract, path, method, operation) {
  const parameters = (operation.parameters ?? [])
    .filter((parameter) => parameter.in === "query")
    .map((parameter) => `<tr><td><code>?${parameter.name}</code></td><td>${escapeHtml(typeOf(contract, parameter.schema))}</td><td>${parameter.required ? "bắt buộc" : ""}</td></tr>`)
    .join("")
  const body = operation.requestBody?.content["application/json"].schema
  const responses = Object.entries(operation.responses).map(([status, reference]) => {
    const response = resolve(contract, reference)
    const media = response.content?.["application/json"]
    const codes = Object.keys(media?.examples ?? {})
    const example = status < "400" && media ? `<pre>${escapeHtml(JSON.stringify(sample(contract, media.schema), null, 2))}</pre>` : ""
    return `<li><b>${status}</b> ${escapeHtml(response.description)} ${codes.map((code) => `<code>${code}</code>`).join(" ")}${example}</li>`
  })

  return `<details data-text="${escapeHtml(`${method} ${path} ${operation.summary} ${operation["x-roles"].join(" ")}`.toLowerCase())}">
<summary><b class="method">${method.toUpperCase()}</b> <code>${escapeHtml(path)}</code> ${escapeHtml(operation.summary)} <i class="${operation["x-status"]}">${operation["x-status"] === "live" ? "đã chạy thật" : "giả lập"}</i>${operation.deprecated ? " <i>đường dẫn cũ</i>" : ""}</summary>
<p>Ai gọi được: ${operation["x-roles"].map((role) => `<code>${role}</code>`).join(" ")}. Việc backend: ${operation["x-ticket"]}.</p>
${operation.description ? `<p>${escapeHtml(operation.description)}</p>` : ""}
${parameters || body ? `<table><tr><th>Gửi lên</th><th>Kiểu</th><th></th></tr>${parameters}${body ? fieldRows(contract, body) : ""}</table>` : ""}
${body ? `<pre>${escapeHtml(JSON.stringify(sample(contract, body), null, 2))}</pre>` : ""}
<ul>${responses.join("")}</ul></details>`
}

export function docsPage(contract) {
  const sections = contract.tags.map(({ name, "x-title": title, description }) => {
    const operations = Object.entries(contract.paths).flatMap(([path, methods]) =>
      Object.entries(methods)
        .filter(([, operation]) => operation.tags.includes(name))
        .map(([method, operation]) => operationHtml(contract, path, method, operation)),
    )
    return `<section><h2 id="${name}">${escapeHtml(title)}</h2>${description ? `<p>${escapeHtml(description)}</p>` : ""}${operations.join("")}</section>`
  })

  return `<!doctype html><html lang="vi"><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>PreludeHealth API</title>
<style>
:root{color-scheme:light dark}body{font:15px/1.5 system-ui,sans-serif;max-width:1000px;margin:0 auto;padding:1rem}
h2{font-size:1.1rem;margin-top:2rem}details{border-top:1px solid #8884;padding:.4rem 0}summary{cursor:pointer}
code,pre,.method{font-family:ui-monospace,monospace;font-size:13px}pre{background:#8882;padding:.7rem;overflow:auto;max-height:24rem}
table{border-collapse:collapse;margin:.5rem 0}td,th{text-align:left;padding:.15rem .8rem .15rem 0;vertical-align:top}
i{font-style:normal;font-size:12px;padding:0 .4rem;border:1px solid #8888;border-radius:1rem}.live{border-color:#2a9d55;color:#2a9d55}
input{font:inherit;width:100%;padding:.5rem;box-sizing:border-box}nav a{margin-right:.8rem}
</style>
<h1>PreludeHealth API</h1>
<p>Bản nháp. Dữ liệu là ví dụ, mọi lần gọi trả cùng một kết quả. Tệp cho công cụ: <a href="/openapi.json">/openapi.json</a>.</p>
<p>${escapeHtml(contract.info.description)}</p>
<input id="filter" type="search" placeholder="Lọc theo đường dẫn, tên hoặc vai trò" aria-label="Lọc API">
<nav><p>${contract.tags.map(({ name, "x-title": title }) => `<a href="#${name}">${escapeHtml(title.replace(/ \(.*/, ""))}</a>`).join(" ")}</p></nav>
${sections.join("")}
<script>
document.querySelector("#filter").addEventListener("input", (event) => {
  const words = event.target.value.toLowerCase().split(/\\s+/)
  for (const item of document.querySelectorAll("details")) item.hidden = !words.every((word) => item.dataset.text.includes(word))
  for (const section of document.querySelectorAll("section")) section.hidden = !section.querySelector("details:not([hidden])")
})
</script></html>`
}
