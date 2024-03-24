# spot-caltopo-syncer

Sync a [SPOT tracking device](https://www.findmespot.com/) location to [Caltopo](https://caltopo.com/) map live tracking positioner.

docs todo
ADD OTHER DEVICE from https://training.caltopo.com/all_users/team-accounts/team-tracking (is there a non team tracking page for this?)

    Call Sign: Enter a call sign, formatted as "{GROUP}-{DEVICE ID}" (ex: SARTRUCKS-14). Choosing a unique GROUP value will help ensure your reports are not confused with another user's.
    Configure your script or custom system to send position reports to our API endpoint: https://caltopo.com/api/v1/position/report/?id=&lat=36.47375&lng=-118.85302
    Enter a label and device color. This is how the beacon will appear on the map.
    Click “Save” and the added device will appear in the Trackable Devices list.



## Config

Configure via environment variables:
```
SPOT_FEED_ID: "XML" ID of spot tracker (json API used but SPOT refer to the feed as XML
CALTOPO_GROUP: 
CALTOPO_DEVICE_ID: 
```

## Deployment
Example `fly.toml` file provided for deploying to [fly.io](https://fly.io/) free tier.

## Unsupported (_Contributions welcome..._)

* Private SPOT feeds.