/**
 * In-page collector adapted from skrub-extract collectPageData (compiled JS).
 */
function collectPageData(args) {
  const {
    keys,
    previewKeys,
    maxElements,
    maxPreviewHtml,
    maxPreviewDepth,
    maxRichPreviews,
  } = args;

        // tsx/esbuild may inject __name() into serialized fns; stub it for the browser.
        const g = globalThis;
        if (typeof g.__name !== "function") {
            g.__name = (fn) => fn;
        }
        const vw = window.innerWidth;
        const vh = window.innerHeight;
        function isRenderable(el) {
            const style = window.getComputedStyle(el);
            if (style.display === "none" || style.visibility === "hidden")
                return false;
            const opacity = Number(style.opacity);
            // Keep scroll-reveal elements that are still at opacity 0 but animating/transformed.
            if (opacity === 0 &&
                style.transform === "none" &&
                (style.animationName === "none" || !style.animationName) &&
                (style.transitionProperty === "none" || !style.transitionProperty || style.transitionProperty === "all" && style.transitionDuration === "0s")) {
                // Truly invisible and static — skip. If transition/animation likely, keep.
                const hasMotion = (style.transitionDuration && style.transitionDuration !== "0s") ||
                    (style.animationDuration && style.animationDuration !== "0s");
                if (!hasMotion)
                    return false;
            }
            const rect = el.getBoundingClientRect();
            if (rect.width < 1 || rect.height < 1)
                return false;
            return true;
        }
        function isInFirstViewport(el) {
            const rect = el.getBoundingClientRect();
            if (rect.bottom < -20 || rect.top > vh + 20)
                return false;
            if (rect.right < -20 || rect.left > vw + 20)
                return false;
            return true;
        }
        function shortText(el) {
            const text = (el.textContent ?? "").replace(/\s+/g, " ").trim();
            if (!text)
                return null;
            return text.slice(0, 120);
        }
        function cssEscapeIdent(value) {
            if (typeof CSS !== "undefined" && typeof CSS.escape === "function") {
                return CSS.escape(value);
            }
            return value.replace(/[^a-zA-Z0-9_-]/g, (ch) => `\\${ch}`);
        }
        function buildSelector(el) {
            if (el.id)
                return `#${cssEscapeIdent(el.id)}`;
            const parts = [];
            let cur = el;
            let depth = 0;
            while (cur && cur.nodeType === 1 && depth < 5) {
                const tag = cur.tagName.toLowerCase();
                let part = tag;
                const parent = cur.parentElement;
                if (parent) {
                    const siblings = Array.from(parent.children).filter((c) => c.tagName === cur.tagName);
                    if (siblings.length > 1) {
                        const idx = siblings.indexOf(cur) + 1;
                        part += `:nth-of-type(${idx})`;
                    }
                }
                parts.unshift(part);
                cur = parent;
                depth += 1;
                if (cur?.id) {
                    parts.unshift(`#${cssEscapeIdent(cur.id)}`);
                    break;
                }
            }
            return parts.join(" > ");
        }
        function readStyles(el, keyList = keys) {
            const computed = window.getComputedStyle(el);
            const out = {};
            for (const key of keyList) {
                const cssKey = key.replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`);
                const val = computed[key] ??
                    computed.getPropertyValue(cssKey);
                if (val)
                    out[key] = val;
            }
            return out;
        }
        function stylesToInline(styles) {
            const SKIP_VAL = new Set([
                "normal",
                "none",
                "auto",
                "static",
                "visible",
                "0s",
                "0px",
                "ease",
                "rgba(0, 0, 0, 0)",
                "transparent",
            ]);
            return Object.entries(styles)
                .map(([k, v]) => {
                const css = k.replace(/[A-Z]/g, (m) => `-${m.toLowerCase()}`);
                // Drop absolute positioning so previews don't fly off-canvas.
                if (css === "position" && (v === "fixed" || v === "absolute" || v === "sticky")) {
                    return "position:relative";
                }
                if (css === "inset" ||
                    css === "top" ||
                    css === "right" ||
                    css === "bottom" ||
                    css === "left") {
                    return "";
                }
                if (css === "transform" && v && v !== "none") {
                    return "";
                }
                // Skip noisy defaults to keep HTML budget for text/SVG children.
                if (SKIP_VAL.has(v))
                    return "";
                if (css.startsWith("animation") || css.startsWith("transition"))
                    return "";
                if (css.startsWith("outline") && v !== "auto")
                    return "";
                return `${css}:${v}`;
            })
                .filter(Boolean)
                .join(";");
        }
        const VOID = new Set([
            "area",
            "base",
            "br",
            "col",
            "embed",
            "hr",
            "img",
            "input",
            "link",
            "meta",
            "param",
            "source",
            "track",
            "wbr",
        ]);
        const SKIP = new Set(["script", "style", "noscript", "template", "iframe"]);
        function serializePreview(root, budget, maxDepth) {
            let used = 0;
            function walk(node, depth) {
                if (used >= budget)
                    return "";
                if (node.nodeType === Node.TEXT_NODE) {
                    const t = node.textContent ?? "";
                    if (!t)
                        return "";
                    used += t.length;
                    return t
                        .replace(/&/g, "&amp;")
                        .replace(/</g, "&lt;")
                        .replace(/>/g, "&gt;");
                }
                if (node.nodeType !== Node.ELEMENT_NODE)
                    return "";
                if (depth > maxDepth) {
                    // Collapse deep trees to text so labels still show.
                    const t = (node.textContent ?? "")
                        .replace(/\s+/g, " ")
                        .trim()
                        .slice(0, 80);
                    if (!t)
                        return "";
                    used += t.length;
                    return t
                        .replace(/&/g, "&amp;")
                        .replace(/</g, "&lt;")
                        .replace(/>/g, "&gt;");
                }
                const el = node;
                const tag = el.tagName.toLowerCase();
                if (SKIP.has(tag))
                    return "";
                // Root uses full token styles; descendants use the lean preview set.
                // When budget is tight, skip descendant styles so text still fits.
                const remaining = budget - used;
                const styles = depth === 0
                    ? readStyles(el, keys)
                    : remaining > 800
                        ? readStyles(el, previewKeys)
                        : {};
                const styleAttr = stylesToInline(styles);
                const attrs = [];
                if (styleAttr && (depth === 0 || remaining > 400)) {
                    attrs.push(`style="${styleAttr.replace(/"/g, "&quot;")}"`);
                }
                if (tag === "img") {
                    const w = el.getAttribute("width");
                    const h = el.getAttribute("height");
                    const alt = el.getAttribute("alt") ?? "";
                    if (w)
                        attrs.push(`width="${w}"`);
                    if (h)
                        attrs.push(`height="${h}"`);
                    attrs.push(`alt="${alt.replace(/"/g, "&quot;")}"`);
                    attrs.push(`src="data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///ywAAAAAAQABAAACAUwAOw=="`);
                }
                if (tag === "a") {
                    attrs.push(`href="#"`);
                }
                if (tag === "svg") {
                    const w = el.getAttribute("width");
                    const h = el.getAttribute("height");
                    const viewBox = el.getAttribute("viewBox");
                    const fill = el.getAttribute("fill");
                    const ariaHidden = el.getAttribute("aria-hidden");
                    if (w)
                        attrs.push(`width="${w}"`);
                    if (h)
                        attrs.push(`height="${h}"`);
                    if (viewBox)
                        attrs.push(`viewBox="${viewBox.replace(/"/g, "&quot;")}"`);
                    if (fill)
                        attrs.push(`fill="${fill.replace(/"/g, "&quot;")}"`);
                    if (ariaHidden)
                        attrs.push(`aria-hidden="${ariaHidden}"`);
                    attrs.push(`xmlns="http://www.w3.org/2000/svg"`);
                }
                if (tag === "path" ||
                    tag === "circle" ||
                    tag === "rect" ||
                    tag === "line" ||
                    tag === "polyline" ||
                    tag === "polygon") {
                    for (const name of [
                        "d",
                        "fill",
                        "stroke",
                        "stroke-width",
                        "stroke-linecap",
                        "stroke-linejoin",
                        "cx",
                        "cy",
                        "r",
                        "x",
                        "y",
                        "width",
                        "height",
                        "points",
                        "x1",
                        "y1",
                        "x2",
                        "y2",
                    ]) {
                        const val = el.getAttribute(name);
                        if (val)
                            attrs.push(`${name}="${val.replace(/"/g, "&quot;")}"`);
                    }
                }
                if (tag === "input" || tag === "textarea" || tag === "button") {
                    const type = el.getAttribute("type");
                    const placeholder = el.getAttribute("placeholder");
                    const value = el.value;
                    if (type)
                        attrs.push(`type="${type}"`);
                    if (placeholder) {
                        attrs.push(`placeholder="${placeholder.replace(/"/g, "&quot;")}"`);
                    }
                    if (value && tag === "input") {
                        attrs.push(`value="${value.replace(/"/g, "&quot;")}"`);
                    }
                }
                const open = `<${tag}${attrs.length ? " " + attrs.join(" ") : ""}>`;
                used += open.length;
                if (VOID.has(tag))
                    return open;
                let inner = "";
                for (const child of Array.from(el.childNodes)) {
                    if (used >= budget)
                        break;
                    inner += walk(child, depth + 1);
                }
                const close = `</${tag}>`;
                used += close.length;
                return open + inner + close;
            }
            return walk(root, 0).slice(0, budget);
        }
        function wantsRichPreview(el) {
            const tag = el.tagName.toLowerCase();
            if (["h1", "h2", "h3", "h4", "button", "input", "textarea", "select", "img", "svg"].includes(tag)) {
                return true;
            }
            const role = (el.getAttribute("role") ?? "").toLowerCase();
            if (role === "button" || role === "heading" || role === "img")
                return true;
            const cls = typeof el.className === "string"
                ? el.className.toLowerCase()
                : "";
            if (cls.includes("btn") || cls.includes("button"))
                return true;
            if (tag === "a" && (cls.includes("btn") || role === "button"))
                return true;
            return tag === "a";
        }
        /** True when the element has its own visual paint (not just layout). */
        function hasOwnVisual(el, style) {
            const tag = el.tagName.toLowerCase();
            if (["img", "svg", "canvas", "video", "picture"].includes(tag))
                return true;
            if (["h1", "h2", "h3", "h4", "h5", "h6", "p", "li", "label", "span"].includes(tag)) {
                const text = (el.textContent ?? "").replace(/\s+/g, " ").trim();
                if (text.length >= 2)
                    return true;
            }
            const bg = style.backgroundColor;
            if (bg &&
                bg !== "transparent" &&
                bg !== "rgba(0, 0, 0, 0)" &&
                !/^rgba\(\s*0\s*,\s*0\s*,\s*0\s*,\s*0\s*\)$/i.test(bg)) {
                return true;
            }
            if (style.backgroundImage && style.backgroundImage !== "none")
                return true;
            const bw = [
                style.borderTopWidth,
                style.borderRightWidth,
                style.borderBottomWidth,
                style.borderLeftWidth,
            ];
            if (bw.some((w) => w && w !== "0px" && w !== "0"))
                return true;
            if (style.boxShadow && style.boxShadow !== "none")
                return true;
            const radii = [
                style.borderTopLeftRadius,
                style.borderTopRightRadius,
                style.borderBottomRightRadius,
                style.borderBottomLeftRadius,
            ];
            if (radii.some((r) => r && r !== "0px" && r !== "0%"))
                return true;
            return false;
        }
        // Broad walk — filter to visually styled / interactive / media / text blocks.
        const interestingSelector = [
            "a",
            "button",
            "input",
            "textarea",
            "select",
            "img",
            "svg",
            "canvas",
            "video",
            "picture",
            "section",
            "article",
            "aside",
            "header",
            "footer",
            "main",
            "nav",
            "li",
            "div",
            "span",
            "p",
            "h1",
            "h2",
            "h3",
            "h4",
            "h5",
            "h6",
            "label",
            "[role]",
            "[class*='btn']",
            "[class*='button']",
            "[class*='card']",
            "[class*='badge']",
        ].join(",");
        const nodes = Array.from(document.querySelectorAll(interestingSelector));
        const seen = new Set();
        const elements = [];
        let seq = 0;
        let richCount = 0;
        for (const el of nodes) {
            if (seen.has(el))
                continue;
            seen.add(el);
            if (!isRenderable(el))
                continue;
            if (elements.length >= maxElements)
                break;
            const style = window.getComputedStyle(el);
            const tag = el.tagName.toLowerCase();
            const interactive = ["a", "button", "input", "textarea", "select"].includes(tag) ||
                !!el.getAttribute("role");
            if (!interactive && !hasOwnVisual(el, style))
                continue;
            const rect = el.getBoundingClientRect();
            const absX = rect.x + window.scrollX;
            const absY = rect.y + window.scrollY;
            let depth = 0;
            let p = el;
            while (p) {
                depth += 1;
                p = p.parentElement;
            }
            const htmlEl = el;
            const disabled = el.disabled === true ||
                el.getAttribute("aria-disabled") === "true" ||
                htmlEl.hasAttribute("disabled");
            let htmlSnippet;
            if (wantsRichPreview(el) && richCount < maxRichPreviews) {
                htmlSnippet = serializePreview(el, maxPreviewHtml, maxPreviewDepth);
                richCount += 1;
            }
            else {
                // Lightweight: root styles + text only (still beats a "Preview" stub).
                const rootStyles = stylesToInline(readStyles(el));
                const tag = el.tagName.toLowerCase();
                const text = shortText(el) ?? "";
                const escaped = text
                    .replace(/&/g, "&amp;")
                    .replace(/</g, "&lt;")
                    .replace(/>/g, "&gt;");
                htmlSnippet = `<${tag}${rootStyles ? ` style="${rootStyles.replace(/"/g, "&quot;")}"` : ""}>${escaped}</${tag}>`;
            }
            const skrubId = `el_${seq++}`;
            let selector = `[data-skrub-id="${skrubId}"]`;
            try {
                el.setAttribute("data-skrub-id", skrubId);
            }
            catch {
                selector = buildSelector(el);
            }
            elements.push({
                id: skrubId,
                tagName: el.tagName.toLowerCase(),
                role: el.getAttribute("role"),
                className: typeof htmlEl.className === "string" ? htmlEl.className : null,
                idAttr: el.id || null,
                type: el.getAttribute("type"),
                nameAttr: el.getAttribute("name"),
                href: el.getAttribute("href"),
                textSample: shortText(el),
                htmlSnippet,
                depth,
                box: {
                    x: Number(absX.toFixed(2)),
                    y: Number(absY.toFixed(2)),
                    width: Number(rect.width.toFixed(2)),
                    height: Number(rect.height.toFixed(2)),
                },
                styles: readStyles(el),
                disabled,
                visible: true,
                selector,
            });
        }
        const passwordFields = Array.from(document.querySelectorAll('input[type="password"]')).filter((el) => isRenderable(el) && isInFirstViewport(el));
        const interactive = Array.from(document.querySelectorAll('a, button, input, textarea, select, [role="button"], [role="link"]')).filter((el) => isRenderable(el) && isInFirstViewport(el));
        const iframeMarkers = Array.from(document.querySelectorAll("iframe"))
            .filter((frame) => {
            const style = window.getComputedStyle(frame);
            if (style.display === "none" || style.visibility === "hidden")
                return false;
            const rect = frame.getBoundingClientRect();
            return rect.width > 2 && rect.height > 2;
        })
            .map((frame) => [
            frame.getAttribute("src") ?? "",
            frame.getAttribute("title") ?? "",
            frame.getAttribute("name") ?? "",
            frame.id ?? "",
            frame.className ?? "",
        ].join(" "));
        const stylesheets = [];
        const stylesheetUrls = [];
        for (const link of Array.from(document.querySelectorAll('link[rel~="stylesheet"][href]'))) {
            const href = link.href;
            if (href)
                stylesheetUrls.push(href);
        }
        for (const sheet of Array.from(document.styleSheets)) {
            try {
                const href = sheet.href;
                if (href)
                    stylesheetUrls.push(href);
                const rules = sheet.cssRules;
                if (!rules)
                    continue;
                const chunks = [];
                for (let i = 0; i < rules.length; i++) {
                    chunks.push(rules[i].cssText);
                }
                stylesheets.push(chunks.join("\n"));
            }
            catch {
                // Cross-origin stylesheet — record href for Node-side fetch.
                try {
                    const href = sheet.href;
                    if (href)
                        stylesheetUrls.push(href);
                }
                catch {
                    // ignore
                }
            }
        }
        // Inline <style> blocks (often host @font-face for self-hosted fonts).
        for (const styleEl of Array.from(document.querySelectorAll("style"))) {
            const text = styleEl.textContent ?? "";
            if (text)
                stylesheets.push(text.slice(0, 100_000));
        }
        const usedFamilies = new Set();
        for (const el of elements) {
            const ff = el.styles.fontFamily;
            if (!ff)
                continue;
            for (const part of ff.split(",")) {
                const name = part.replace(/^["']|["']$/g, "").trim();
                if (name &&
                    !["serif", "sans-serif", "monospace", "cursive", "fantasy", "system-ui", "ui-sans-serif", "ui-serif", "ui-monospace", "ui-rounded", "emoji", "math", "fangsong", "inherit", "initial", "unset"].includes(name.toLowerCase())) {
                    usedFamilies.add(name.toLowerCase());
                }
            }
        }
        const documentFonts = [];
        try {
            let n = 0;
            document.fonts.forEach((f) => {
                if (n >= 200)
                    return;
                n += 1;
                const family = String(f.family ?? "").replace(/^["']|["']$/g, "");
                if (!family)
                    return;
                documentFonts.push({
                    family,
                    weight: String(f.weight ?? "400"),
                    style: String(f.style ?? "normal"),
                    status: String(f.status ?? ""),
                });
                if (f.status === "loaded") {
                    usedFamilies.add(family.toLowerCase());
                }
            });
        }
        catch {
            // document.fonts unavailable
        }
        const pageWidth = Math.max(document.documentElement.scrollWidth, document.body?.scrollWidth ?? 0, document.documentElement.clientWidth);
        const pageHeight = Math.max(document.documentElement.scrollHeight, document.body?.scrollHeight ?? 0, document.documentElement.clientHeight);
        return {
            title: document.title,
            visibleText: (document.body?.innerText ?? "").slice(0, 8000),
            bodyHtml: (document.body?.innerHTML ?? "").slice(0, 12_000),
            passwordFieldsInViewport: passwordFields.length,
            interactiveInViewport: interactive.length,
            iframeMarkers,
            stylesheets,
            elements,
            pageSize: {
                width: Math.round(pageWidth),
                height: Math.round(pageHeight),
            },
            fontMeta: {
                stylesheetUrls: Array.from(new Set(stylesheetUrls)),
                usedFamilies: Array.from(usedFamilies),
                documentFonts,
            },
        };
}
