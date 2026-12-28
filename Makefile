# Only what must work before Task is installed, and the iPhone and iPad apps, which don't use Task.
# Everything else is in Taskfile.yml (task --list).
.PHONY: setup ios-iphone ios-iphone-max ios-ipad ios-device
setup: ## Install the tools that build Zenmark (Wails CLI, Task, frontend packages)
	@sh build/setup.sh

# Settings: APP=cookbook, SIM="simulator name", DEVICE="device name", TEAM=, BUNDLE_ID= (apps/ios/run.sh).
ios-iphone: ## Build the iOS app and open it in an iPhone Pro simulator
	@apps/ios/run.sh iphone
ios-iphone-max: ## The same, in an iPhone Pro Max simulator
	@apps/ios/run.sh iphone-max
ios-ipad: ## The same, in an iPad simulator
	@apps/ios/run.sh ipad
ios-device: ## Build the iOS app, sign it, and open it on the connected iPhone or iPad
	@apps/ios/run.sh device
