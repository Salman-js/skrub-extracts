/**
 * In-page inspect reader adapted from skrub-extract readElement (compiled JS).
 */
function readElement(args) {
  const { sel, keys, childKeys, maxChildren, maxDepth, attr } = args;

        const g = globalThis;
        if (typeof g.__name !== "function")
            g.__name = (fn) => fn;
        const el = document.querySelector(sel);
        if (!el)
            return null;
        function readStyles(node, list) {
            const computed = window.getComputedStyle(node);
            const out = {};
            for (const key of list) {
                const css = key.replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`);
                const val = computed[key] ?? computed.getPropertyValue(css);
                if (val)
                    out[key] = val;
            }
            return out;
        }
        function esc(v) {
            return typeof CSS !== "undefined" && typeof CSS.escape === "function"
                ? CSS.escape(v)
                : v.replace(/[^a-zA-Z0-9_-]/g, (ch) => `\\${ch}`);
        }
        function cssPath(node) {
            if (node.id)
                return `#${esc(node.id)}`;
            const parts = [];
            let cur = node;
            let depth = 0;
            while (cur && cur.nodeType === 1 && depth < 6) {
                let part = cur.tagName.toLowerCase();
                const parent = cur.parentElement;
                if (parent) {
                    const same = Array.from(parent.children).filter((c) => c.tagName === cur.tagName);
                    if (same.length > 1)
                        part += `:nth-of-type(${same.indexOf(cur) + 1})`;
                }
                parts.unshift(part);
                cur = parent;
                depth += 1;
                if (cur?.id) {
                    parts.unshift(`#${esc(cur.id)}`);
                    break;
                }
            }
            return parts.join(" > ");
        }
        function shortText(node, max) {
            const t = (node.textContent ?? "").replace(/\s+/g, " ").trim();
            return t ? t.slice(0, max) : null;
        }
        const rect = el.getBoundingClientRect();
        const absX = rect.x + window.scrollX;
        const absY = rect.y + window.scrollY;
        const htmlEl = el;
        const tag = el.tagName.toLowerCase();
        const tagged = el.getAttribute("data-skrub-id");
        const stable = tagged ? `[data-skrub-id="${tagged}"]` : cssPath(el);
        const rootStyles = readStyles(el, keys);
        const inlineBits = Object.entries(readStyles(el, childKeys))
            .filter(([, v]) => v && v !== "normal" && v !== "none" && v !== "0px" && v !== "rgba(0, 0, 0, 0)")
            .map(([k, v]) => `${k.replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`)}:${v}`)
            .join(";");
        const text = shortText(el, 200) ?? "";
        const htmlSnippet = `<${tag}${inlineBits ? ` style="${inlineBits.replace(/"/g, "&quot;")}"` : ""}>${text
            .replace(/&/g, "&amp;")
            .replace(/</g, "&lt;")
            .replace(/>/g, "&gt;")}</${tag}>`;
        let depthCount = 0;
        for (let p = el; p; p = p.parentElement)
            depthCount += 1;
        const children = [];
        const queue = Array.from(el.children).map((node) => ({
            node,
            depth: 1,
        }));
        while (queue.length && children.length < maxChildren) {
            const { node, depth } = queue.shift();
            const t = node.tagName.toLowerCase();
            if (["script", "style", "noscript", "template"].includes(t))
                continue;
            const r = node.getBoundingClientRect();
            const visible = r.width >= 1 && r.height >= 1 && window.getComputedStyle(node).visibility !== "hidden";
            if (visible) {
                children.push({
                    tagName: t,
                    textSample: shortText(node, 80),
                    className: typeof node.className === "string" ? node.className || null : null,
                    box: {
                        x: Number((r.x - rect.x).toFixed(2)),
                        y: Number((r.y - rect.y).toFixed(2)),
                        width: Number(r.width.toFixed(2)),
                        height: Number(r.height.toFixed(2)),
                    },
                    styles: readStyles(node, childKeys),
                });
            }
            if (depth < maxDepth) {
                for (const c of Array.from(node.children))
                    queue.push({ node: c, depth: depth + 1 });
            }
        }
        const probe = el.getAttribute(attr);
        return {
            snapshot: {
                id: tagged ?? "",
                tagName: tag,
                role: el.getAttribute("role"),
                className: typeof htmlEl.className === "string" ? htmlEl.className : null,
                idAttr: el.id || null,
                type: el.getAttribute("type"),
                nameAttr: el.getAttribute("name"),
                href: el.getAttribute("href"),
                textSample: shortText(el, 120),
                htmlSnippet,
                depth: depthCount,
                box: {
                    x: Number(absX.toFixed(2)),
                    y: Number(absY.toFixed(2)),
                    width: Number(rect.width.toFixed(2)),
                    height: Number(rect.height.toFixed(2)),
                },
                styles: rootStyles,
                disabled: el.disabled === true ||
                    el.getAttribute("aria-disabled") === "true" ||
                    htmlEl.hasAttribute("disabled"),
                visible: rect.width >= 1 && rect.height >= 1,
                selector: probe ? `[${attr}="${probe}"]` : stable,
            },
            stableSelector: stable,
            taggedId: tagged,
            children,
        };
}
