const imageInput = document.querySelector("#post-image-input");
const imageError = document.querySelector("#post-image-error");
const preview = document.querySelector("#post-body-preview");
const body = imageInput.form.elements.body;
const marker = "![첨부 이미지](attachment:preview)";
const allowedTypes = ["image/png", "image/jpeg", "image/gif", "image/webp"];
let objectURL;

function renderPreview(target = preview) {
  const content = document.createDocumentFragment();
  for (const block of body.value.trim().split(/\r?\n\r?\n/)) {
    if (!block) continue;
    const image = block.match(/^!\[([^\]]*)\]\(([^\n]*)\)$/);
    if (image) {
      const source = image[2] === "attachment:preview" ? objectURL : image[2];
      if (source && (source === objectURL || /^https:\/\//i.test(source) || /^\/media\/[a-f0-9]{64}$/.test(source))) {
        const figure = document.createElement("figure");
        const picture = document.createElement("img");
        picture.className = "post-image";
        picture.alt = image[1];
        picture.src = source;
        picture.dataset.source = image[2];
        figure.append(picture);
        content.append(figure);
        continue;
      }
    }
    if (block.startsWith("- ")) {
      const list = document.createElement("ul");
      for (const line of block.split(/\r?\n/)) {
        const item = document.createElement("li");
        item.textContent = line.replace(/^- /, "");
        list.append(item);
      }
      content.append(list);
      continue;
    }
    if (block.startsWith("```") && block.endsWith("```") && block.includes("\n")) {
      const pre = document.createElement("pre");
      const code = document.createElement("code");
      code.textContent = block.slice(block.indexOf("\n") + 1, -3);
      pre.append(code);
      content.append(pre);
      continue;
    }
    const heading = block.startsWith("## ");
    const element = document.createElement(heading ? "h2" : "p");
    element.textContent = heading ? block.slice(3) : block;
    content.append(element);
  }
  target.replaceChildren(content);
}

body.addEventListener("input", () => renderPreview());
renderPreview();

imageInput.addEventListener("change", () => {
  if (visualMode && visualDirty) syncBody();
  if (objectURL) URL.revokeObjectURL(objectURL);
  objectURL = undefined;
  imageError.hidden = true;
  const file = imageInput.files[0];
  if (!file || file.size > 1024 * 1024 || !allowedTypes.includes(file.type)) {
    body.value = body.value.replaceAll(marker, "");
    if (file) {
      imageError.textContent = file.size > 1024 * 1024
        ? "이미지가 1 MiB를 초과합니다. 더 작은 이미지를 선택하세요."
        : "PNG, JPEG, GIF, WebP 이미지를 선택하세요.";
      imageError.hidden = false;
      imageInput.value = "";
    }
    renderPreview(visualMode ? richBody : preview);
    return;
  }
  objectURL = URL.createObjectURL(file);
  if (visualMode) {
    const previous = richBody.querySelector('img[data-source="attachment:preview"]');
    if (previous) {
      previous.src = objectURL;
    } else {
      const figure = document.createElement("figure");
      const img = document.createElement("img");
      img.className = "post-image";
      img.alt = "첨부 이미지";
      img.src = objectURL;
      img.dataset.source = "attachment:preview";
      figure.append(img);
      const block = selectedBlock();
      if (block) block.after(figure);
      else richBody.append(figure);
      const next = document.createElement("p");
      next.append(document.createElement("br"));
      figure.after(next);
      window.getSelection()?.collapse(next, 0);
      richBody.focus();
    }
    syncBody();
    return;
  }
  if (!body.value.includes(marker)) {
    body.setRangeText("\n\n" + marker + "\n\n", body.selectionEnd, body.selectionEnd, "end");
  }
  renderPreview();
});

const richBody = document.querySelector("#rich-body");
const visualEditor = document.querySelector("#visual-editor");
const markdownEditor = document.querySelector("#markdown-editor");
const visualButton = document.querySelector("#visual-mode");
const markdownButton = document.querySelector("#markdown-mode");
let visualMode = false;
let activeBlock;
let visualDirty = false;

function selectedBlock() {
  let node = window.getSelection()?.anchorNode;
  while (node && node !== richBody && node.parentNode !== richBody) node = node.parentNode;
  return node?.parentNode === richBody ? node : activeBlock?.parentNode === richBody ? activeBlock : null;
}

function syncBody() {
  const blocks = [];
  for (const node of richBody.childNodes) {
    const text = node.innerText ?? node.textContent;
    const image = node.tagName === "FIGURE" ? node.querySelector("img[data-source]") : null;
    if (image) blocks.push("![" + image.alt + "](" + image.dataset.source + ")");
    else if (node.tagName === "H2") blocks.push("## " + text);
    else if (node.tagName === "PRE") blocks.push("```\n" + text + "\n```");
    else if (node.tagName === "UL") blocks.push(Array.from(node.children, item => "- " + item.innerText).join("\n"));
    else if (text.trim()) blocks.push(text);
  }
  body.value = blocks.join("\n\n");
  visualDirty = false;
}

function switchMode(visual) {
  if (visualMode && visualDirty) syncBody();
  visualMode = visual;
  visualEditor.hidden = !visual;
  markdownEditor.hidden = visual;
  visualEditor.style.display = visual ? "" : "none";
  markdownEditor.style.display = visual ? "none" : "grid";
  richBody.contentEditable = String(visual);
  body.required = !visual;
  visualButton.setAttribute("aria-pressed", String(visual));
  markdownButton.setAttribute("aria-pressed", String(!visual));
  renderPreview(visual ? richBody : preview);
  (visual ? richBody : body).focus();
}

document.addEventListener("selectionchange", () => {
  if (visualMode && richBody.contains(window.getSelection()?.anchorNode)) activeBlock = selectedBlock();
});
richBody.addEventListener("input", () => { visualDirty = true; });
richBody.addEventListener("paste", event => {
  event.preventDefault();
  document.execCommand("insertText", false, event.clipboardData.getData("text/plain"));
});
for (const button of document.querySelectorAll("[data-format]")) {
  button.addEventListener("mousedown", event => event.preventDefault());
  button.addEventListener("click", () => {
    richBody.focus();
    if (button.dataset.format === "ul") document.execCommand("insertUnorderedList");
    else document.execCommand("formatBlock", false, button.dataset.format);
    visualDirty = true;
  });
}
imageInput.form.addEventListener("submit", event => {
  if (!visualMode) return;
  if (visualDirty) syncBody();
  if (!body.value.trim()) {
    event.preventDefault();
    richBody.focus();
  }
});
visualButton.addEventListener("click", () => switchMode(true));
markdownButton.addEventListener("click", () => switchMode(false));
document.querySelector("#editor-modes").hidden = false;
switchMode(true);
