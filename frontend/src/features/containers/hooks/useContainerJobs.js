import { useCallback, useEffect, useState } from 'react';

// Tasks started from the Containers page (creations and template downloads).
// Kept in this browser only, as a convenience: the source of truth for each
// task is Proxmox itself (the UPID) and the audit log.
const STORAGE_KEY = 'astronomican.containers.jobs';
const MAX_JOBS = 100;

function load() {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    const list = raw ? JSON.parse(raw) : [];
    return Array.isArray(list) ? list : [];
  } catch {
    return [];
  }
}

function save(list) {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(list.slice(0, MAX_JOBS)));
  } catch {
    // storage unavailable: the list just does not survive a reload
  }
}

let nextSeq = 1;

export function useContainerJobs() {
  const [jobs, setJobs] = useState(load);

  useEffect(() => save(jobs), [jobs]);

  const add = useCallback((job) => {
    const id = `${Date.now()}-${nextSeq++}`;
    setJobs((list) => [{ id, state: 'pending', at: new Date().toISOString(), ...job }, ...list].slice(0, MAX_JOBS));
    return id;
  }, []);

  const update = useCallback((id, patch) => {
    setJobs((list) => list.map((j) => (j.id === id ? { ...j, ...patch } : j)));
  }, []);

  const clearFinished = useCallback(() => {
    setJobs((list) => list.filter((j) => j.state === 'pending' || j.state === 'running'));
  }, []);

  return { jobs, add, update, clearFinished };
}
