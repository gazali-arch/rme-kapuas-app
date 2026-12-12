(function () {
  'use strict';

  var status = document.getElementById('tv-connection');
  if (!status) { return; }

  function showConnectionError() {
    status.hidden = false;
  }

  document.body.addEventListener('htmx:sendError', showConnectionError);
  document.body.addEventListener('htmx:timeout', showConnectionError);
  document.body.addEventListener('htmx:afterRequest', function (event) {
    if (event.detail && event.detail.successful) {
      status.hidden = true;
    } else {
      showConnectionError();
    }
  });
}());
