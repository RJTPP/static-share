// Talks to the server and keeps what it last said.

import { t } from "./words.js";

// Everything that the lists show: sites, waiting uploads, settings.
export const state = { sites: [], waiting: [], groups: [] };

export const site = (id) => state.sites.find((s) => s.id === id);

// Problem is an error whose text is meant for the owner.
export class Problem extends Error {
  constructor(status, answer) {
    super(answer.error || t("error.server"));
    this.status = status;
    this.answer = answer;
  }
}

// part writes the path of a file as it has to be in an address. Nothing in a name can lead elsewhere:
// browsers also read "%2e%2e" as "..".
export const part = (path) => path.split("/").map((name) => {
  if (name === "" || name === "." || name === "..") throw new Error("not the path of a file");
  return encodeURIComponent(name);
}).join("/");

let loggedOut = () => {};
export const onLoggedOut = (then) => { loggedOut = then; };

export async function call(method, path, body) {
  let response;
  const headers = { Accept: "application/json" };
  if (body !== undefined && !(body instanceof FormData) && !(body instanceof Blob)) {
    headers["Content-Type"] = "application/json";
    body = JSON.stringify(body);
  }
  try {
    response = await fetch(`/api/${path}`, { method, headers, body });
  } catch {
    throw new Problem(0, { error: t("error.noAnswer") });
  }
  return read(response.status, await response.text());
}

// file returns a file of a site as a Blob.
export async function file(id, path, type) {
  let response;
  try {
    response = await fetch(`/api/sites/${id}/files/${part(path)}`);
    if (response.ok) return new Blob([await response.blob()], { type });
  } catch {
    throw new Problem(0, { error: t("error.noAnswer") });
  }
  return read(response.status, await response.text());
}

function read(status, text) {
  let answer = {};
  try { answer = JSON.parse(text); } catch {}
  if (status === 401) loggedOut();
  if (status < 200 || status > 299) throw new Problem(status, answer);
  return answer;
}

// refresh asks for the lists again.
export const refresh = async () => Object.assign(state, await call("GET", "state"));

// change sends something about a site and puts the server's answer in the list.
export async function change(method, path, body) {
  const answer = await call(method, path, body);
  if (answer.site) keep(answer.site);
  return answer.site;
}

export function keep(changed) {
  const i = state.sites.findIndex((s) => s.id === changed.id);
  if (i < 0) state.sites.unshift(changed);
  else state.sites[i] = changed;
}

// send uploads a form with progress. It returns the promise and a way to stop.
export function send(path, form, progress) {
  const request = new XMLHttpRequest();
  const done = new Promise((resolve, reject) => {
    request.open("POST", `/api/${path}`);
    request.upload.addEventListener("progress", (e) => {
      if (e.lengthComputable) progress(Math.min(99, Math.floor((e.loaded / e.total) * 100)));
    });
    request.upload.addEventListener("load", () => progress(100));
    request.addEventListener("load", () => {
      try { resolve(read(request.status, request.responseText)); } catch (problem) { reject(problem); }
    });
    request.addEventListener("error", () => reject(new Problem(0, { error: t("error.noAnswer") })));
    request.send(form);
  });
  return { done, stop: () => request.abort() };
}
