import { useEffect, useRef, useState } from 'react';

export interface RealtimeEvent {
  type: string;
  conversation_id?: string;
  role?: string;
  stage?: string;
  delta?: string;
}

type EventListener = (ev: RealtimeEvent) => void;
type StatusListener = (live: boolean) => void;

interface Channel {
  es: EventSource | null;
  listeners: Set<EventListener>;
  statusListeners: Set<StatusListener>;
  live: boolean;
  errors: number;
  retryTimer: number | null;
}

const channels = new Map<string, Channel>();
const MAX_ERRORS = 4;
const RETRY_DELAY_MS = 30000;

function getChannel(url: string): Channel {
  let ch = channels.get(url);
  if (!ch) {
    ch = { es: null, listeners: new Set(), statusListeners: new Set(), live: false, errors: 0, retryTimer: null };
    channels.set(url, ch);
  }
  return ch;
}

function setLive(ch: Channel, live: boolean) {
  if (ch.live === live) return;
  ch.live = live;
  ch.statusListeners.forEach((fn) => fn(live));
}

function connect(url: string, ch: Channel) {
  if (ch.es || typeof EventSource === 'undefined') return;
  const es = new EventSource(url, { withCredentials: true });
  ch.es = es;
  es.onopen = () => {
    ch.errors = 0;
    setLive(ch, true);
  };
  es.onmessage = (e) => {
    let ev: RealtimeEvent;
    try {
      ev = JSON.parse(e.data) as RealtimeEvent;
    } catch {
      return;
    }
    ch.listeners.forEach((fn) => fn(ev));
  };
  es.onerror = () => {
    setLive(ch, false);
    ch.errors += 1;
    if (ch.errors >= MAX_ERRORS) {
      // Stop the browser's endless reconnect loop. Callers fall back to
      // polling and the stream is retried after a cool-down.
      es.close();
      ch.es = null;
      if (ch.retryTimer) window.clearTimeout(ch.retryTimer);
      ch.retryTimer = window.setTimeout(() => {
        ch.retryTimer = null;
        if (ch.listeners.size > 0) {
          ch.errors = 0;
          connect(url, ch);
        }
      }, RETRY_DELAY_MS);
    }
  };
}

function closeIfIdle(url: string, ch: Channel) {
  if (ch.listeners.size > 0) return;
  ch.es?.close();
  ch.es = null;
  if (ch.retryTimer) {
    window.clearTimeout(ch.retryTimer);
    ch.retryTimer = null;
  }
  setLive(ch, false);
  channels.delete(url);
}

function subscribeRealtime(url: string, listener: EventListener): () => void {
  const ch = getChannel(url);
  ch.listeners.add(listener);
  connect(url, ch);
  let active = true;
  return () => {
    if (!active) return;
    active = false;
    ch.listeners.delete(listener);
    closeIfIdle(url, ch);
  };
}

function subscribeRealtimeStatus(url: string, listener: StatusListener): () => void {
  const ch = getChannel(url);
  ch.statusListeners.add(listener);
  listener(ch.live);
  let active = true;
  return () => {
    if (!active) return;
    active = false;
    ch.statusListeners.delete(listener);
  };
}

/**
 * Subscribes to a server-sent event stream and returns whether the stream is
 * currently connected. One EventSource per URL is shared by every component
 * (e.g. admin layout and handoff page) so the browser's connection limit is
 * never exhausted; when the stream is down callers fall back to polling.
 */
export function useRealtime(url: string | null, onEvent: EventListener): boolean {
  const [live, setLive] = useState(false);
  const handlerRef = useRef(onEvent);
  handlerRef.current = onEvent;

  useEffect(() => {
    if (!url) {
      setLive(false);
      return;
    }
    const offEvent = subscribeRealtime(url, (ev) => handlerRef.current(ev));
    const offStatus = subscribeRealtimeStatus(url, setLive);
    return () => {
      offEvent();
      offStatus();
    };
  }, [url]);

  return live;
}
