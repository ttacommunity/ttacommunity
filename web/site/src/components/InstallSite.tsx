/** The offer to install the site as an app on this device: the browser's own prompt where it gives one, the steps on an iPhone or iPad. */
import { tr } from '@ttac/shared/i18n';
import { useEffect, useState } from 'react';
import { onInstallChange, promptInstall, thisDeviceOffer, type InstallOffer } from '../lib/install';

/** InstallSite shows the install button or Apple's steps, and nothing once the site is installed or where neither works. */
export default function InstallSite() {
  const [offer, setOffer] = useState<InstallOffer>('none');
  useEffect(() => {
    setOffer(thisDeviceOffer());
    return onInstallChange(() => setOffer(thisDeviceOffer()));
  }, []);
  if (offer === 'prompt') {
    return (
      <button type="button" className="btn-antique" onClick={() => void promptInstall()}>
        {tr('Install the site as an app')}
      </button>
    );
  }
  if (offer === 'apple') {
    return <p>{tr('To get notifications on an iPhone or iPad, add the site to your Home Screen: tap Share, then Add to Home Screen.')}</p>;
  }
  return null;
}
