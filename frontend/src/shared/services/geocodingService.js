import { api } from './api';

let countriesPromise = null;
let countriesByCode = {};

async function loadCountries() {
  if (countriesPromise) return countriesPromise;
  countriesPromise = api
    .get('/geocoding/countries')
    .then((payload) => {
      const list = Array.isArray(payload?.countries) ? payload.countries : [];
      countriesByCode = list.reduce((acc, entry) => {
        if (entry?.code) acc[entry.code.toUpperCase()] = entry;
        return acc;
      }, {});
      return list;
    })
    .catch(() => {
      countriesPromise = null;
      return [];
    });
  return countriesPromise;
}

export async function listAvailableCountries() {
  const list = await loadCountries();
  return list.map((c) => c.code);
}

export async function listCountriesWithNames() {
  const list = await loadCountries();
  return list.map((c) => ({ code: c.code, name: c.name || c.code }));
}

export async function getCountryName(code) {
  if (!code) return null;
  await loadCountries();
  const entry = countriesByCode[code.toUpperCase()];
  return entry?.name || null;
}

export function clearGeocodingCache() {
  countriesPromise = null;
  countriesByCode = {};
}

export async function geocodeLocation(rawInput, options = {}) {
  let city = '';
  let country = '';

  if (typeof rawInput === 'string' && rawInput) {
    const parts = rawInput
      .split(',')
      .map((p) => p.trim())
      .filter(Boolean);
    if (parts.length === 1) {
      city = parts[0];
    } else if (parts.length > 1) {
      city = parts[0];
      country = parts[parts.length - 1];
    }
  }

  if (!city && options.city) city = String(options.city);
  if (!country && options.country) country = String(options.country);

  city = (city || '').trim();
  country = (country || '').trim();

  if (!city) return null;

  try {
    const params = new URLSearchParams();
    params.set('city', city);
    if (country) params.set('country', country);
    const result = await api.get(`/geocoding/lookup?${params.toString()}`);
    if (!result || !result.found) return null;
    return {
      latitude: Number(result.latitude),
      longitude: Number(result.longitude),
      name: result.city,
      country: result.country,
      admin1: result.admin1 || null,
    };
  } catch (err) {
    if (err && /404/.test(err.message)) return null;
    throw err;
  }
}
