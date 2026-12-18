<#macro content>
  <#assign morning = ["register", "login-verify-email", "login-update-password"]?seq_contains(pageId)>
  <aside class="tapestry" data-scene="${morning?then('dawn', 'dusk')}" aria-label="Interactive mountain landscape">
    <canvas aria-hidden="true"></canvas>
    <button type="button" hidden aria-label="Pause animation">
      <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
        <path d="M4 2h3v12H4zm5 0h3v12H9z"/>
        <path d="M4 2l10 6-10 6z"/>
      </svg>
    </button>
  </aside>
  <script type="module" src="${url.resourcesPath}/landscape.js"></script>
</#macro>
