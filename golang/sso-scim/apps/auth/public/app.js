const $ = (id) => document.getElementById(id);

const { apiURL } = await fetch("/config.json").then((res) => res.json());

// where the link from the letter leads
const callbackURL = "/?verified";

const messages = {
  EMAIL_NOT_VERIFIED: "Email не подтверждён. Мы отправили новое письмо, откройте ссылку из него.",
  INVALID_EMAIL_OR_PASSWORD: "Неверный email или пароль.",
};

let token = null;

async function auth(path, body) {
  const res = await fetch(`/api/auth${path}`, body && {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    throw new Error(messages[data?.code] ?? data?.message ?? `auth ответил ${res.status}`);
  }
  return data;
}

function show(id, value) {
  $(id).textContent = typeof value === "string" ? value : JSON.stringify(value, null, 2);
}

// Only reads the token. Checking the signature is the job of the API.
function decode(part) {
  const bytes = Uint8Array.from(atob(part.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0));
  return JSON.parse(new TextDecoder().decode(bytes));
}

function showExpiry() {
  if (!token) {
    $("expiry").textContent = "";
    return;
  }
  const left = Math.round(token.payload.exp - Date.now() / 1000);
  $("expiry").textContent = left > 0
    ? `Действует ещё ${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")}.`
    : "Срок истёк.";
}

function setToken(raw) {
  if (raw) {
    const [header, payload] = raw.split(".");
    token = { raw, header: decode(header), payload: decode(payload) };
    show("token", { header: token.header, payload: token.payload });
  } else {
    token = null;
    show("token", "Токена пока нет");
  }
  $("call").disabled = !token;
  showExpiry();
}

async function getToken() {
  setToken((await auth("/token")).token);
}

async function refresh() {
  const data = await auth("/get-session");

  $("signed-out").hidden = Boolean(data);
  $("signed-in").hidden = !data;
  $("status").textContent = data ? `Вы вошли как ${data.user.email}` : "Вы не вошли";

  setToken(null);
  show("response", "Запроса ещё не было");

  if (data) {
    // the session token is a secret, there is no need to put it on the screen
    const { token: _, ...session } = data.session;
    show("session", { user: data.user, session });
    await getToken();
  }
}

async function callAPI(raw) {
  let res;
  try {
    res = await fetch(`${apiURL}/v1/me`, { headers: raw ? { Authorization: `Bearer ${raw}` } : {} });
  } catch {
    throw new Error(`${apiURL} недоступен: не запущен или не разрешает CORS для этой страницы`);
  }
  show("response", `${res.status}\n${JSON.stringify(await res.json(), null, 2)}`);
}

function notify(text) {
  $("notice").textContent = text;
  $("notice").hidden = !text;
}

async function run(button, action) {
  notify("");
  $("error").hidden = true;
  if (button) button.disabled = true;
  try {
    await action();
  } catch (error) {
    $("error").textContent = error.message;
    $("error").hidden = false;
  } finally {
    if (button) button.disabled = button.id === "call" && !token;
  }
}

$("form").addEventListener("submit", (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  const { email, password } = Object.fromEntries(new FormData(form));

  run(event.submitter, async () => {
    if (event.submitter?.value === "sign-up") {
      await auth("/sign-up/email", { email, password, name: email.split("@")[0], callbackURL });
      form.reset();
      // the same answer for a taken email: the page must not reveal who is registered
      notify(`Проверьте почту ${email}: откройте ссылку из письма, затем войдите.`);
      return;
    }

    await auth("/sign-in/email", { email, password, callbackURL });
    form.reset();
    await refresh();
  });
});

$("sign-out").addEventListener("click", (event) => run(event.currentTarget, async () => {
  await auth("/sign-out", {});
  await refresh();
}));
$("get-token").addEventListener("click", (event) => run(event.currentTarget, getToken));
$("call").addEventListener("click", (event) => run(event.currentTarget, () => callAPI(token?.raw)));
$("call-anonymous").addEventListener("click", (event) => run(event.currentTarget, () => callAPI(null)));

setInterval(showExpiry, 1000);
await run(null, refresh);

const params = new URLSearchParams(location.search);
if (params.has("error")) {
  $("error").textContent = "Ссылка недействительна или устарела. Войдите, и мы пришлём новую.";
  $("error").hidden = false;
} else if (params.has("verified")) {
  notify("Email подтверждён, теперь можно войти.");
}
// so that the message does not come back after a refresh
history.replaceState(null, "", "/");
