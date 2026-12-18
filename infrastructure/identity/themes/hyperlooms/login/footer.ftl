<#macro content>
  <#assign bloom = ["register", "login-verify-email", "login-update-password"]?seq_contains(pageId)>
  <aside class="sculpture" data-shape="${bloom?then('bloom', 'knot')}" aria-label="Generative artwork">
    <canvas aria-hidden="true"></canvas>
    <noscript><img src="${url.resourcesPath}/${bloom?then('orbit', 'eclipse')}.webp" alt=""/></noscript>
    <div class="plate" aria-hidden="true">
      <span>${bloom?then('02', '01')}</span>
      ${bloom?then('Solar bloom', 'Orbital knot')}
    </div>
    <button type="button" hidden aria-label="Pause animation">
      <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
        <path d="M4 2h3v12H4zm5 0h3v12H9z"/>
        <path d="M4 2l10 6-10 6z"/>
      </svg>
    </button>
  </aside>
  <script type="module" src="${url.resourcesPath}/kinetic.js"></script>
</#macro>
