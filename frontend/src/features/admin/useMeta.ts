import { useEffect, useState } from 'react';
import { request } from '../../shared/http';
import type { Meta } from './types';

let cached: Meta | null = null;
let inflight: Promise<Meta> | null = null;

export function useMeta(): Meta | null {
  const [meta, setMeta] = useState<Meta | null>(cached);
  useEffect(() => {
    if (cached) {
      setMeta(cached);
      return;
    }
    if (!inflight) {
      inflight = request<Meta>('/meta').then((m) => {
        cached = m;
        return m;
      });
    }
    let alive = true;
    inflight
      .then((m) => {
        if (alive) setMeta(m);
      })
      .catch(() => {
        inflight = null;
      });
    return () => {
      alive = false;
    };
  }, []);
  return meta;
}
