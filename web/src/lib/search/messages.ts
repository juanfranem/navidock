import { addMessages } from '#lib/i18n/index.js';
import en from './i18n/en.json';
import es from './i18n/es.json';

// The search.* messages load with the quick-search dialog, not with the page (M22m AC7).
addMessages({ en, es });
