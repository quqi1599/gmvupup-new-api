/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useTranslation } from 'react-i18next'

import { Response } from '@/components/ai-elements/response'
import { CopyButton } from '@/components/copy-button'
import { buttonVariants } from '@/components/ui/button'

import {
  GUIDE_MARKDOWN,
  GUIDE_MARKDOWN_PATH,
  GUIDE_SECTIONS,
} from '../guide-content'

export function IntegrationGuide() {
  const { t } = useTranslation()
  return (
    <>
      <aside className='gmv-doc-notice' aria-labelledby='guide-agent-title'>
        <h2 id='guide-agent-title' className='mb-2 font-semibold'>
          {t('Use this guide with an agent')}
        </h2>
        <p className='leading-relaxed'>
          {t(
            'Send the Markdown source link and your task to your agent. If it cannot open links, copy the full Markdown and paste it into the chat.'
          )}
        </p>
        <div className='mt-3 flex flex-wrap items-center gap-2'>
          <CopyButton
            value={GUIDE_MARKDOWN}
            variant='outline'
            size='sm'
            aria-label={t('Copy Markdown')}
          >
            {t('Copy Markdown')}
          </CopyButton>
          <a
            href={GUIDE_MARKDOWN_PATH}
            target='_blank'
            rel='noopener noreferrer'
            className={buttonVariants({ variant: 'ghost', size: 'sm' })}
          >
            {t('Markdown source')}
          </a>
        </div>
      </aside>
      <article lang='zh-CN' className='gmv-doc-guide'>
        {GUIDE_SECTIONS.map((section) => (
          <section
            key={section.id}
            id={section.id}
            className={section.title ? 'gmv-doc-section' : 'gmv-doc-overview'}
          >
            {section.title && <h2>{section.title}</h2>}
            <Response>{section.markdown}</Response>
          </section>
        ))}
      </article>
    </>
  )
}
