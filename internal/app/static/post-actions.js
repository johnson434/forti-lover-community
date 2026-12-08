const deleteForm = document.querySelector("#post-delete");
if (deleteForm) {
  deleteForm.addEventListener("submit", event => {
    if (!window.confirm("이 게시글을 정말 삭제하시겠어요?")) event.preventDefault();
  });
  deleteForm.querySelector("button").disabled = false;
}

const externalDialog = document.querySelector("#external-link-dialog");
const externalHost = document.querySelector("#external-link-host");
const externalURL = document.querySelector("#external-link-url");
const externalContinue = document.querySelector("#external-link-continue");
let previousLink;

function confirmExternalLink(event) {
  const link = event.target.closest("a[href]");
  if (!link || (event.type === "auxclick" && event.button !== 1)) return;
  const target = new URL(link.href);
  if ((target.protocol !== "https:" && target.protocol !== "http:") ||
      target.origin === window.location.origin) return;

  event.preventDefault();
  previousLink = link;
  externalHost.textContent = target.host;
  externalURL.textContent = target.href;
  externalContinue.href = target.href;
  externalDialog.showModal();
}
externalContinue.addEventListener("click", () => externalDialog.close());
externalDialog.addEventListener("close", () => previousLink?.focus());

const postContent = document.querySelector("#post-content");
postContent?.addEventListener("click", confirmExternalLink);
postContent?.addEventListener("auxclick", confirmExternalLink);
