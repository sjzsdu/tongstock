import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

/** 术语表用词必须与用户可见文案一致（review round 2）。 */
const srcDir = fileURLToPath(new URL('../', import.meta.url));
const read = (rel: string) => readFileSync(`${srcDir}${rel}`, 'utf8');

const userFacingFiles = [
  'pages/Dashboard.tsx',
  'pages/Methods.tsx',
  'pages/MyMethods.tsx',
  'components/methods/MethodSummaryCard.tsx',
  'components/methods/MethodValidationDrawer.tsx',
  'components/dashboard/CandidateExplanation.tsx',
  'pages/SelectionResult.tsx',
  'lib/candidateExplanation.ts',
  'pages/Paradigms.tsx',
  'components/dashboard/MethodMechanismDiagram.tsx',
  'components/DiscoverResearchPanel.tsx',
];

describe('术语表用词与界面文案一致', () => {
  it.each(userFacingFiles)('%s 不再出现旧词「证据门槛 / 样本外」', (file) => {
    expect(read(file), file).not.toMatch(/证据门槛|样本外/);
  });

  it('「名额」只以术语「买入名额」出现', () => {
    for (const file of userFacingFiles) {
      const withoutFullTerm = read(file).replaceAll('买入名额', '');
      expect(withoutFullTerm, file).not.toMatch(/名额/);
    }
  });
});
