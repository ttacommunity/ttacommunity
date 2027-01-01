/** The site's content: text pages and cards in MDX (Markdown with maths and components), edited by MR. */
import { defineCollection } from 'astro:content';
import { glob } from 'astro/loaders';
import { z } from 'astro/zod';

const pages = defineCollection({
  loader: glob({ pattern: '*.mdx', base: './src/content' }),
  schema: z.object({
    title: z.string(),
    /** Shown as "Last edited", as written. */
    updated: z.string(),
  }),
});

const faq = defineCollection({
  loader: glob({ pattern: '*.mdx', base: './src/content/faq' }),
  schema: z.object({
    /** The tab's id in the address, e.g. /ratings/faq/#glicko-mp. */
    tab: z.string(),
    label: z.string(),
    order: z.number(),
    /** The key of the feature the tab belongs to, when admin can hide it. */
    feature: z.string().optional(),
  }),
});

/** TTA Pulse's guide and FAQ. */
const pulse = defineCollection({
  loader: glob({ pattern: '*.mdx', base: './src/content/pulse' }),
  schema: z.object({ title: z.string(), subtitle: z.string() }),
});

export const collections = { pages, faq, pulse };
