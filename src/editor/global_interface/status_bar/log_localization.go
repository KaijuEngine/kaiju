package status_bar

import "kaijuengine.com/localization"

// Only localize known, complete editor diagnostics. The log file, trace,
// asset paths and unrecognized messages from games and plugins stay intact.
func logCaption(m *localization.Messages, source string) string {
	switch source {
	case "skipping content thumbnail":
		return m.Label("editor.log.skipThumbnail", source)
	case "failed to query power status":
		return m.Label("editor.log.powerStatus", source)
	case "using cached component discovery":
		return m.Label("editor.log.useDiscoveryCache", source)
	case "writing component discovery cache":
		return m.Label("editor.log.writeDiscoveryCache", source)

	case "ADB install failed":
		return m.Label("editor.log.aDBInstallFailed", source)
	case "ADB launch failed":
		return m.Label("editor.log.aDBLaunchFailed", source)
	case "Animation workspace":
		return m.Label("editor.log.animationWorkspace", source)
	case "Applying editor view distance":
		return m.Label("editor.log.applyingEditorViewDistance", source)
	case "Asset workspace unavailable":
		return m.Label("editor.log.assetWorkspaceUnavailable", source)
	case "Authoring validation failed":
		return m.Label("editor.log.authoringValidationFailed", source)
	case "Baking RVT low mips":
		return m.Label("editor.log.bakingRVTLowMips", source)
	case "Blender reimport":
		return m.Label("editor.log.blenderReimport", source)
	case "Building WebAssembly game":
		return m.Label("editor.log.buildingWebAssemblyGame", source)
	case "Built iOS app":
		return m.Label("editor.log.builtIOSApp", source)
	case "Cannot check content for deletion":
		return m.Label("editor.log.cannotCheckContentForDeletion", source)
	case "Cannot check content references":
		return m.Label("editor.log.cannotCheckContentReferences", source)
	case "Cannot clear recent folders":
		return m.Label("editor.log.cannotClearRecentFolders", source)
	case "Cannot confirm shortcut change":
		return m.Label("editor.log.cannotConfirmShortcutChange", source)
	case "Cannot load recent folders":
		return m.Label("editor.log.cannotLoadRecentFolders", source)
	case "Cannot open reference":
		return m.Label("editor.log.cannotOpenReference", source)
	case "Cannot open references":
		return m.Label("editor.log.cannotOpenReferences", source)
	case "Cannot read Virtualized Geometry settings":
		return m.Label("editor.log.cannotReadVirtualizedGeometrySettings", source)
	case "Cannot resolve source path":
		return m.Label("editor.log.cannotResolveSourcePath", source)
	case "Cannot save recent folders":
		return m.Label("editor.log.cannotSaveRecentFolders", source)
	case "Cannot show deletion confirmation":
		return m.Label("editor.log.cannotShowDeletionConfirmation", source)
	case "Cannot validate authoring":
		return m.Label("editor.log.cannotValidateAuthoring", source)
	case "Checking content references before deletion":
		return m.Label("editor.log.checkingContentReferencesBeforeDeletion", source)
	case "Checking project authoring…":
		return m.Label("editor.log.checkingProjectAuthoring", source)
	case "Closing terrain preview":
		return m.Label("editor.log.closingTerrainPreview", source)
	case "Closing terrain render target":
		return m.Label("editor.log.closingTerrainRenderTarget", source)
	case "Compression dialog":
		return m.Label("editor.log.compressionDialog", source)
	case "Content deletion incomplete. See errors for failed files.":
		return m.Label("editor.log.contentDeletionIncompleteSeeErrorsForFailedFiles", source)
	case "Content has no tags":
		return m.Label("editor.log.contentHasNoTags", source)
	case "Could not add script tool to palette":
		return m.Label("editor.log.couldNotAddScriptToolToPalette", source)
	case "Could not inspect GI contribution":
		return m.Label("editor.log.couldNotInspectGIContribution", source)
	case "Could not open attribute menu":
		return m.Label("editor.log.couldNotOpenAttributeMenu", source)
	case "Could not persist extension preferences":
		return m.Label("editor.log.couldNotPersistExtensionPreferences", source)
	case "Could not read extension preferences":
		return m.Label("editor.log.couldNotReadExtensionPreferences", source)
	case "Crash reporter unavailable":
		return m.Label("editor.log.crashReporterUnavailable", source)
	case "Creating shaded comparison":
		return m.Label("editor.log.creatingShadedComparison", source)
	case "Creating template project...":
		return m.Label("editor.log.creatingTemplateProject", source)
	case "Deleted content":
		return m.Label("editor.log.deletedContent", source)
	case "Development archive uses live lighting":
		return m.Label("editor.log.developmentArchiveUsesLiveLighting", source)
	case "Development build uses live lighting":
		return m.Label("editor.log.developmentBuildUsesLiveLighting", source)
	case "Editor MCP listening":
		return m.Label("editor.log.editorMCPListening", source)
	case "Embedded content belongs to its source file":
		return m.Label("editor.log.embeddedContentBelongsToItsSourceFile", source)
	case "Enter a whole number of RVT levels":
		return m.Label("editor.log.enterAWholeNumberOfRVTLevels", source)
	case "Expected Terrain action options to be strings":
		return m.Label("editor.log.expectedTerrainActionOptionsToBeStrings", source)
	case "Failed to capture the screenshot":
		return m.Label("editor.log.failedToCaptureTheScreenshot", source)
	case "Failed to create template project":
		return m.Label("editor.log.failedToCreateTemplateProject", source)
	case "Failed to delete content":
		return m.Label("editor.log.failedToDeleteContent", source)
	case "Failed to encode the png file":
		return m.Label("editor.log.failedToEncodeThePngFile", source)
	case "Failed to open scripting workspace":
		return m.Label("editor.log.failedToOpenScriptingWorkspace", source)
	case "Failed to open system browser":
		return m.Label("editor.log.failedToOpenSystemBrowser", source)
	case "Failed to read directory":
		return m.Label("editor.log.failedToReadDirectory", source)
	case "Failed to write the screenshot file":
		return m.Label("editor.log.failedToWriteTheScreenshotFile", source)
	case "Fitting RVT volume":
		return m.Label("editor.log.fittingRVTVolume", source)
	case "GI data unavailable, using live lighting":
		return m.Label("editor.log.gIDataUnavailableUsingLiveLighting", source)
	case "Git URL input element not found":
		return m.Label("editor.log.gitURLInputElementNotFound", source)
	case "Git URL is empty":
		return m.Label("editor.log.gitURLIsEmpty", source)
	case "Git plugin added and recompilation started":
		return m.Label("editor.log.gitPluginAddedAndRecompilationStarted", source)
	case "Git plugin removed from storage":
		return m.Label("editor.log.gitPluginRemovedFromStorage", source)
	case "Gradle build completed successfully":
		return m.Label("editor.log.gradleBuildCompletedSuccessfully", source)
	case "Gradle build failed":
		return m.Label("editor.log.gradleBuildFailed", source)
	case "Gradle clean completed successfully":
		return m.Label("editor.log.gradleCleanCompletedSuccessfully", source)
	case "Gradle clean failed":
		return m.Label("editor.log.gradleCleanFailed", source)
	case "Ignoring translation override":
		return m.Label("editor.log.ignoringTranslationOverride", source)
	case "Invalid editor language":
		return m.Label("editor.log.invalidEditorLanguage", source)
	case "Live preview disconnected":
		return m.Label("editor.log.livePreviewDisconnected", source)
	case "Loading editor translations":
		return m.Label("editor.log.loadingEditorTranslations", source)
	case "Loading gizmo graphics":
		return m.Label("editor.log.loadingGizmoGraphics", source)
	case "Loading gizmo text":
		return m.Label("editor.log.loadingGizmoText", source)
	case "Loading gizmo texture":
		return m.Label("editor.log.loadingGizmoTexture", source)
	case "Loading lighting":
		return m.Label("editor.log.loadingLighting", source)
	case "Losslessly optimized web textures and fonts":
		return m.Label("editor.log.losslesslyOptimizedWebTexturesAndFonts", source)
	case "Lua extension":
		return m.Label("editor.log.luaExtension", source)
	case "Lua extension event failed":
		return m.Label("editor.log.luaExtensionEventFailed", source)
	case "Lua extension reload":
		return m.Label("editor.log.luaExtensionReload", source)
	case "MCP disabled":
		return m.Label("editor.log.mCPDisabled", source)
	case "Motion FX unavailable":
		return m.Label("editor.log.motionFXUnavailable", source)
	case "No pixels were returned for the frame":
		return m.Label("editor.log.noPixelsWereReturnedForTheFrame", source)
	case "No unsaved changes":
		return m.Label("editor.log.noUnsavedChanges", source)
	case "Open Animation first":
		return m.Label("editor.log.openAnimationFirst", source)
	case "Open Material Studio first":
		return m.Label("editor.log.openMaterialStudioFirst", source)
	case "Open Motion FX first":
		return m.Label("editor.log.openMotionFXFirst", source)
	case "Open the Terrain tab first":
		return m.Label("editor.log.openTheTerrainTabFirst", source)
	case "Open the VFX workspace to save an effect":
		return m.Label("editor.log.openTheVFXWorkspaceToSaveAnEffect", source)
	case "Opening Kaiju browser after system dialog failed":
		return m.Label("editor.log.openingKaijuBrowserAfterSystemDialogFailed", source)
	case "Opening RVT":
		return m.Label("editor.log.openingRVT", source)
	case "Opening RVT bake settings":
		return m.Label("editor.log.openingRVTBakeSettings", source)
	case "Opening RVT dialog":
		return m.Label("editor.log.openingRVTDialog", source)
	case "Opening RVT for baking":
		return m.Label("editor.log.openingRVTForBaking", source)
	case "Opening terrain":
		return m.Label("editor.log.openingTerrain", source)
	case "Packed lossless web geometry":
		return m.Label("editor.log.packedLosslessWebGeometry", source)
	case "Preview crash report":
		return m.Label("editor.log.previewCrashReport", source)
	case "Project template created successfully":
		return m.Label("editor.log.projectTemplateCreatedSuccessfully", source)
	case "Provide a Content folder or omit the folder option":
		return m.Label("editor.log.provideAContentFolderOrOmitTheFolderOption", source)
	case "RVT volume preview failed":
		return m.Label("editor.log.rVTVolumePreviewFailed", source)
	case "Referenced entity missing or locked":
		return m.Label("editor.log.referencedEntityMissingOrLocked", source)
	case "Refreshing Lua extensions":
		return m.Label("editor.log.refreshingLuaExtensions", source)
	case "Refreshing status bar":
		return m.Label("editor.log.refreshingStatusBar", source)
	case "Release dependencies":
		return m.Label("editor.log.releaseDependencies", source)
	case "Requesting automatic signing in Xcode":
		return m.Label("editor.log.requestingAutomaticSigningInXcode", source)
	case "Restored texture from comparison snapshot":
		return m.Label("editor.log.restoredTextureFromComparisonSnapshot", source)
	case "Run a playtest to create the results folder":
		return m.Label("editor.log.runAPlaytestToCreateTheResultsFolder", source)
	case "Save All canceled":
		return m.Label("editor.log.saveAllCanceled", source)
	case "Save All finished":
		return m.Label("editor.log.saveAllFinished", source)
	case "Save All is unavailable while saving or closing":
		return m.Label("editor.log.saveAllIsUnavailableWhileSavingOrClosing", source)
	case "Save All stopped":
		return m.Label("editor.log.saveAllStopped", source)
	case "Saved RVT low mips":
		return m.Label("editor.log.savedRVTLowMips", source)
	case "Saving language preference":
		return m.Label("editor.log.savingLanguagePreference", source)
	case "Saving project settings":
		return m.Label("editor.log.savingProjectSettings", source)
	case "Screenshot captured":
		return m.Label("editor.log.screenshotCaptured", source)
	case "Select an entity first":
		return m.Label("editor.log.selectAnEntityFirst", source)
	case "Showing Stage preview prompt":
		return m.Label("editor.log.showingStagePreviewPrompt", source)
	case "Some legacy terrain sources could not be moved into Content":
		return m.Label("editor.log.someLegacyTerrainSourcesCouldNotBeMovedIntoContent", source)
	case "Stage components ready":
		return m.Label("editor.log.stageComponentsReady", source)
	case "Stage panel resizing disabled for missing handle":
		return m.Label("editor.log.stagePanelResizingDisabledForMissingHandle", source)
	case "Stage preview ready, loading components":
		return m.Label("editor.log.stagePreviewReadyLoadingComponents", source)
	case "Stage terrain texture preview":
		return m.Label("editor.log.stageTerrainTexturePreview", source)
	case "Texture compression menu":
		return m.Label("editor.log.textureCompressionMenu", source)
	case "Texture release":
		return m.Label("editor.log.textureRelease", source)
	case "The dragged asset is no longer available":
		return m.Label("editor.log.theDraggedAssetIsNoLongerAvailable", source)
	case "The name for the content can't be left blank, ignoring change":
		return m.Label("editor.log.theNameForTheContentCanTBeLeftBlankIgnoringChange", source)
	case "Unable to show unsaved changes":
		return m.Label("editor.log.unableToShowUnsavedChanges", source)
	case "Updating Virtualized Geometry":
		return m.Label("editor.log.updatingVirtualizedGeometry", source)
	case "VFX editor":
		return m.Label("editor.log.vFXEditor", source)
	case "Viewport tool stopped":
		return m.Label("editor.log.viewportToolStopped", source)
	case "Web export keeping original textures (FFmpeg unavailable)":
		return m.Label("editor.log.webExportKeepingOriginalTexturesFFmpegUnavailable", source)
	case "Web game exported. Serve this folder on localhost or HTTPS":
		return m.Label("editor.log.webGameExportedServeThisFolderOnLocalhostOrHTTPS", source)
	case "Windows Jump List recent projects unavailable":
		return m.Label("editor.log.windowsJumpListRecentProjectsUnavailable", source)
	case "WorkspaceContentUI.removeContent called but workspace is nil":
		return m.Label("editor.log.workspaceContentUIRemoveContentCalledButWorkspaceIsNil", source)
	case "a build is already in progress":
		return m.Label("editor.log.aBuildIsAlreadyInProgress", source)
	case "a material is already being compiled to attach to this entity, please wait":
		return m.Label("editor.log.aMaterialIsAlreadyBeingCompiledToAttachToThisEntityPlease", source)
	case "a plugin download is already in progress, please wait":
		return m.Label("editor.log.aPluginDownloadIsAlreadyInProgressPleaseWait", source)
	case "a plugin with the given key is already registered":
		return m.Label("editor.log.aPluginWithTheGivenKeyIsAlreadyRegistered", source)
	case "a workspace with the given id is already registered":
		return m.Label("editor.log.aWorkspaceWithTheGivenIdIsAlreadyRegistered", source)
	case "action palette index is out of range":
		return m.Label("editor.log.actionPaletteIndexIsOutOfRange", source)
	case "added content to table of contents":
		return m.Label("editor.log.addedContentToTableOfContents", source)
	case "adding Content folder":
		return m.Label("editor.log.addingContentFolder", source)
	case "android:name attribute not found and no <activity> tag to insert into":
		return m.Label("editor.log.androidNameAttributeNotFoundAndNoActivityTagToInsertInto", source)
	case "application has been deployed on the target Android device":
		return m.Label("editor.log.applicationHasBeenDeployedOnTheTargetAndroidDevice", source)
	case "at least two selected entities are required to create a constraint chain":
		return m.Label("editor.log.atLeastTwoSelectedEntitiesAreRequiredToCreateAConstraintChain", source)
	case "attach a live game preview first":
		return m.Label("editor.log.attachALiveGamePreviewFirst", source)
	case "attempted to register a workspace with an empty ID":
		return m.Label("editor.log.attemptedToRegisterAWorkspaceWithAnEmptyID", source)
	case "audio preview failed":
		return m.Label("editor.log.audioPreviewFailed", source)
	case "audio preview needs an audio device":
		return m.Label("editor.log.audioPreviewNeedsAnAudioDevice", source)
	case "automation game exited":
		return m.Label("editor.log.automationGameExited", source)
	case "automation game shutdown timed out, forcing exit":
		return m.Label("editor.log.automationGameShutdownTimedOutForcingExit", source)
	case "blank name supplied for creating a table of contents, skipping creation":
		return m.Label("editor.log.blankNameSuppliedForCreatingATableOfContentsSkippingCreation", source)
	case "build.gradle.kts not found":
		return m.Label("editor.log.buildGradleKtsNotFound", source)
	case "building Android native libraries":
		return m.Label("editor.log.buildingAndroidNativeLibraries", source)
	case "building android APK":
		return m.Label("editor.log.buildingAndroidAPK", source)
	case "cannot create Stage Reference":
		return m.Label("editor.log.cannotCreateStageReference", source)
	case "cannot list playtests":
		return m.Label("editor.log.cannotListPlaytests", source)
	case "cannot paste field":
		return m.Label("editor.log.cannotPasteField", source)
	case "cannot place invalid texture":
		return m.Label("editor.log.cannotPlaceInvalidTexture", source)
	case "cannot run playtest":
		return m.Label("editor.log.cannotRunPlaytest", source)
	case "cannot set field":
		return m.Label("editor.log.cannotSetField", source)
	case "cannot start build":
		return m.Label("editor.log.cannotStartBuild", source)
	case "changing Always package":
		return m.Label("editor.log.changingAlwaysPackage", source)
	case "choose a folder under Content":
		return m.Label("editor.log.chooseAFolderUnderContent", source)
	case "choose a signed axis in an idle perspective pane":
		return m.Label("editor.log.chooseASignedAxisInAnIdlePerspectivePane", source)
	case "choose world or local while the gizmo is idle":
		return m.Label("editor.log.chooseWorldOrLocalWhileTheGizmoIsIdle", source)
	case "clipboard does not contain a stage selection":
		return m.Label("editor.log.clipboardDoesNotContainAStageSelection", source)
	case "closing VFX render target":
		return m.Label("editor.log.closingVFXRenderTarget", source)
	case "closing VFX render view":
		return m.Label("editor.log.closingVFXRenderView", source)
	case "compiling the project":
		return m.Label("editor.log.compilingTheProject", source)
	case "compiling the project with tags":
		return m.Label("editor.log.compilingTheProjectWithTags", source)
	case "completed full Android build":
		return m.Label("editor.log.completedFullAndroidBuild", source)
	case "completed reading through code for bindable data":
		return m.Label("editor.log.completedReadingThroughCodeForBindableData", source)
	case "component discovery failed":
		return m.Label("editor.log.componentDiscoveryFailed", source)
	case "copied entity data values":
		return m.Label("editor.log.copiedEntityDataValues", source)
	case "copying content to android assets":
		return m.Label("editor.log.copyingContentToAndroidAssets", source)
	case "copying stock content to the project database":
		return m.Label("editor.log.copyingStockContentToTheProjectDatabase", source)
	case "could not change content ID":
		return m.Label("editor.log.couldNotChangeContentID", source)
	case "could not find the entity data on the target":
		return m.Label("editor.log.couldNotFindTheEntityDataOnTheTarget", source)
	case "could not find the source file path for the selected content":
		return m.Label("editor.log.couldNotFindTheSourceFilePathForTheSelectedContent", source)
	case "could not locate the content in the content workspace":
		return m.Label("editor.log.couldNotLocateTheContentInTheContentWorkspace", source)
	case "could not remember build configuration":
		return m.Label("editor.log.couldNotRememberBuildConfiguration", source)
	case "could not remove GUID transaction file":
		return m.Label("editor.log.couldNotRemoveGUIDTransactionFile", source)
	case "could not restore component field":
		return m.Label("editor.log.couldNotRestoreComponentField", source)
	case "could not set the title in source":
		return m.Label("editor.log.couldNotSetTheTitleInSource", source)
	case "creating Content":
		return m.Label("editor.log.creatingContent", source)
	case "creating Motion preview":
		return m.Label("editor.log.creatingMotionPreview", source)
	case "creating game bootstrap code files":
		return m.Label("editor.log.creatingGameBootstrapCodeFiles", source)
	case "creating project code structure":
		return m.Label("editor.log.creatingProjectCodeStructure", source)
	case "creating workspace management files":
		return m.Label("editor.log.creatingWorkspaceManagementFiles", source)
	case "currently there isn't an editor that can open the content":
		return m.Label("editor.log.currentlyThereIsnTAnEditorThatCanOpenTheContent", source)
	case "defaulting to 3D camera mode":
		return m.Label("editor.log.defaultingTo3DCameraMode", source)
	case "double clicking this type of content is not supported":
		return m.Label("editor.log.doubleClickingThisTypeOfContentIsNotSupported", source)
	case "dropping this type of content into the stage is not supported":
		return m.Label("editor.log.droppingThisTypeOfContentIntoTheStageIsNotSupported", source)
	case "editing Motion parameter":
		return m.Label("editor.log.editingMotionParameter", source)
	case "editing effect parameter":
		return m.Label("editor.log.editingEffectParameter", source)
	case "editor does not support plugin recompilation":
		return m.Label("editor.log.editorDoesNotSupportPluginRecompilation", source)
	case "editor update stopped":
		return m.Label("editor.log.editorUpdateStopped", source)
	case "editor window is not available":
		return m.Label("editor.log.editorWindowIsNotAvailable", source)
	case "editor: StalePlugins cannot determine module path; skipping plugin":
		return m.Label("editor.log.editorStalePluginsCannotDetermineModulePathSkippingPlugin", source)
	case "editor: StalePlugins cannot resolve binary mtime; skipping check":
		return m.Label("editor.log.editorStalePluginsCannotResolveBinaryMtimeSkippingCheck", source)
	case "editor: StalePlugins walk failed; skipping plugin":
		return m.Label("editor.log.editorStalePluginsWalkFailedSkippingPlugin", source)
	case "editor: cannot session-disable plugin (no module path); modal may re-appear on next launch":
		return m.Label("editor.log.editorCannotSessionDisablePluginNoModulePathModalMayReAppear", source)
	case "editor: failed to determine plugin module path; treating as missing":
		return m.Label("editor.log.editorFailedToDeterminePluginModulePathTreatingAsMissing", source)
	case "editor: failed to show startup-validation modal; proceeding to project picker":
		return m.Label("editor.log.editorFailedToShowStartupValidationModalProceedingToProjectPicker", source)
	case "editor: pluginSourceMaxMtime failed to stat candidate; continuing":
		return m.Label("editor.log.editorPluginSourceMaxMtimeFailedToStatCandidateContinuing", source)
	case "editor: pluginSourceMaxMtime walk error; continuing":
		return m.Label("editor.log.editorPluginSourceMaxMtimeWalkErrorContinuing", source)
	case "editor: validateCompiledPlugins missing-check failed; proceeding to project picker":
		return m.Label("editor.log.editorValidateCompiledPluginsMissingCheckFailedProceedingToProjectPicker", source)
	case "editor: validateCompiledPlugins stale-check failed; proceeding to project picker":
		return m.Label("editor.log.editorValidateCompiledPluginsStaleCheckFailedProceedingToProjectPicker", source)
	case "editor_plugin: RegisterPlugin key does not look like a module path":
		return m.Label("editor.log.editorPluginRegisterPluginKeyDoesNotLookLikeAModulePath", source)
	case "enable the Scripting workspace first":
		return m.Label("editor.log.enableTheScriptingWorkspaceFirst", source)
	case "enable the Stage navigation overlay first":
		return m.Label("editor.log.enableTheStageNavigationOverlayFirst", source)
	case "entity was not found":
		return m.Label("editor.log.entityWasNotFound", source)
	case "error reading the mesh file":
		return m.Label("editor.log.errorReadingTheMeshFile", source)
	case "exactly one entity must be selected":
		return m.Label("editor.log.exactlyOneEntityMustBeSelected", source)
	case "failed to add replace to engine go.mod":
		return m.Label("editor.log.failedToAddReplaceToEngineGoMod", source)
	case "failed to add require to engine go.mod":
		return m.Label("editor.log.failedToAddRequireToEngineGoMod", source)
	case "failed to add the content to the table of contents":
		return m.Label("editor.log.failedToAddTheContentToTheTableOfContents", source)
	case "failed to build the Go code":
		return m.Label("editor.log.failedToBuildTheGoCode", source)
	case "failed to cache Kaiju Jump List icon":
		return m.Label("editor.log.failedToCacheKaijuJumpListIcon", source)
	case "failed to compile the editor":
		return m.Label("editor.log.failedToCompileTheEditor", source)
	case "failed to compile the material":
		return m.Label("editor.log.failedToCompileTheMaterial", source)
	case "failed to configure project engine":
		return m.Label("editor.log.failedToConfigureProjectEngine", source)
	case "failed to configure stage default render view":
		return m.Label("editor.log.failedToConfigureStageDefaultRenderView", source)
	case "failed to copy stage entity":
		return m.Label("editor.log.failedToCopyStageEntity", source)
	case "failed to copy the android template project to build folder":
		return m.Label("editor.log.failedToCopyTheAndroidTemplateProjectToBuildFolder", source)
	case "failed to copy the header file into the cpp folder":
		return m.Label("editor.log.failedToCopyTheHeaderFileIntoTheCppFolder", source)
	case "failed to create audio source":
		return m.Label("editor.log.failedToCreateAudioSource", source)
	case "failed to create camera":
		return m.Label("editor.log.failedToCreateCamera", source)
	case "failed to create constraint gizmo":
		return m.Label("editor.log.failedToCreateConstraintGizmo", source)
	case "failed to create editor picking material":
		return m.Label("editor.log.failedToCreateEditorPickingMaterial", source)
	case "failed to create editor picking render view":
		return m.Label("editor.log.failedToCreateEditorPickingRenderView", source)
	case "failed to create entity":
		return m.Label("editor.log.failedToCreateEntity", source)
	case "failed to create gameplay component":
		return m.Label("editor.log.failedToCreateGameplayComponent", source)
	case "failed to create light":
		return m.Label("editor.log.failedToCreateLight", source)
	case "failed to create plugin project":
		return m.Label("editor.log.failedToCreatePluginProject", source)
	case "failed to create stage camera preview render target":
		return m.Label("editor.log.failedToCreateStageCameraPreviewRenderTarget", source)
	case "failed to create stage camera preview render view":
		return m.Label("editor.log.failedToCreateStageCameraPreviewRenderView", source)
	case "failed to create stage render target":
		return m.Label("editor.log.failedToCreateStageRenderTarget", source)
	case "failed to create stage render view":
		return m.Label("editor.log.failedToCreateStageRenderView", source)
	case "failed to create the default texture":
		return m.Label("editor.log.failedToCreateTheDefaultTexture", source)
	case "failed to create the new folder":
		return m.Label("editor.log.failedToCreateTheNewFolder", source)
	case "failed to create the primitive mesh":
		return m.Label("editor.log.failedToCreateThePrimitiveMesh", source)
	case "failed to create the project":
		return m.Label("editor.log.failedToCreateTheProject", source)
	case "failed to create the standard material":
		return m.Label("editor.log.failedToCreateTheStandardMaterial", source)
	case "failed to create the texture from it's data":
		return m.Label("editor.log.failedToCreateTheTextureFromItSData", source)
	case "failed to create the texture resource":
		return m.Label("editor.log.failedToCreateTheTextureResource", source)
	case "failed to decode the application icon file":
		return m.Label("editor.log.failedToDecodeTheApplicationIconFile", source)
	case "failed to decode the entity template file":
		return m.Label("editor.log.failedToDecodeTheEntityTemplateFile", source)
	case "failed to delete selected entities":
		return m.Label("editor.log.failedToDeleteSelectedEntities", source)
	case "failed to deserialize the entry point stage":
		return m.Label("editor.log.failedToDeserializeTheEntryPointStage", source)
	case "failed to deserialize the mesh set":
		return m.Label("editor.log.failedToDeserializeTheMeshSet", source)
	case "failed to deserialize the table of contents file":
		return m.Label("editor.log.failedToDeserializeTheTableOfContentsFile", source)
	case "failed to destroy editor gizmo picking render target":
		return m.Label("editor.log.failedToDestroyEditorGizmoPickingRenderTarget", source)
	case "failed to destroy editor gizmo picking render view":
		return m.Label("editor.log.failedToDestroyEditorGizmoPickingRenderView", source)
	case "failed to destroy editor picking render target":
		return m.Label("editor.log.failedToDestroyEditorPickingRenderTarget", source)
	case "failed to destroy editor picking render view":
		return m.Label("editor.log.failedToDestroyEditorPickingRenderView", source)
	case "failed to destroy hidden stage render view":
		return m.Label("editor.log.failedToDestroyHiddenStageRenderView", source)
	case "failed to destroy stage camera preview render view":
		return m.Label("editor.log.failedToDestroyStageCameraPreviewRenderView", source)
	case "failed to drop replace from engine go.mod":
		return m.Label("editor.log.failedToDropReplaceFromEngineGoMod", source)
	case "failed to drop require from engine go.mod":
		return m.Label("editor.log.failedToDropRequireFromEngineGoMod", source)
	case "failed to encode keyboard shortcuts":
		return m.Label("editor.log.failedToEncodeKeyboardShortcuts", source)
	case "failed to encode the pixel buffer from the GPU for the mesh preview image":
		return m.Label("editor.log.failedToEncodeThePixelBufferFromTheGPUForTheMesh", source)
	case "failed to execute the html template":
		return m.Label("editor.log.failedToExecuteTheHtmlTemplate", source)
	case "failed to extract package name from manifest":
		return m.Label("editor.log.failedToExtractPackageNameFromManifest", source)
	case "failed to find all references for content":
		return m.Label("editor.log.failedToFindAllReferencesForContent", source)
	case "failed to find cached data for id":
		return m.Label("editor.log.failedToFindCachedDataForId", source)
	case "failed to find submesh in mesh content":
		return m.Label("editor.log.failedToFindSubmeshInMeshContent", source)
	case "failed to find the applicationId in build.gradle.kts":
		return m.Label("editor.log.failedToFindTheApplicationIdInBuildGradleKts", source)
	case "failed to find the config to add tag to content":
		return m.Label("editor.log.failedToFindTheConfigToAddTagToContent", source)
	case "failed to find the content category for type":
		return m.Label("editor.log.failedToFindTheContentCategoryForType", source)
	case "failed to find the entity material":
		return m.Label("editor.log.failedToFindTheEntityMaterial", source)
	case "failed to find the entity texture":
		return m.Label("editor.log.failedToFindTheEntityTexture", source)
	case "failed to find the matching stage content":
		return m.Label("editor.log.failedToFindTheMatchingStageContent", source)
	case "failed to find the mesh material":
		return m.Label("editor.log.failedToFindTheMeshMaterial", source)
	case "failed to find the plugins folder":
		return m.Label("editor.log.failedToFindThePluginsFolder", source)
	case "failed to find the primitive mesh data":
		return m.Label("editor.log.failedToFindThePrimitiveMeshData", source)
	case "failed to find the table of contents in cache":
		return m.Label("editor.log.failedToFindTheTableOfContentsInCache", source)
	case "failed to find the texture material":
		return m.Label("editor.log.failedToFindTheTextureMaterial", source)
	case "failed to format regenerated engine go.mod":
		return m.Label("editor.log.failedToFormatRegeneratedEngineGoMod", source)
	case "failed to generate a preview for mesh":
		return m.Label("editor.log.failedToGenerateAPreviewForMesh", source)
	case "failed to generate a preview for mesh with no drawable submeshes":
		return m.Label("editor.log.failedToGenerateAPreviewForMeshWithNoDrawableSubmeshes", source)
	case "failed to get git plugin module":
		return m.Label("editor.log.failedToGetGitPluginModule", source)
	case "failed to get stderr pipe for Gradle":
		return m.Label("editor.log.failedToGetStderrPipeForGradle", source)
	case "failed to get stderr pipe for Gradle clean":
		return m.Label("editor.log.failedToGetStderrPipeForGradleClean", source)
	case "failed to get stdout pipe for Gradle":
		return m.Label("editor.log.failedToGetStdoutPipeForGradle", source)
	case "failed to get stdout pipe for Gradle clean":
		return m.Label("editor.log.failedToGetStdoutPipeForGradleClean", source)
	case "failed to identify the project window":
		return m.Label("editor.log.failedToIdentifyTheProjectWindow", source)
	case "failed to import content":
		return m.Label("editor.log.failedToImportContent", source)
	case "failed to import keyboard shortcuts":
		return m.Label("editor.log.failedToImportKeyboardShortcuts", source)
	case "failed to initialize viewport world pass":
		return m.Label("editor.log.failedToInitializeViewportWorldPass", source)
	case "failed to initialize workspace":
		return m.Label("editor.log.failedToInitializeWorkspace", source)
	case "failed to launch code editor":
		return m.Label("editor.log.failedToLaunchCodeEditor", source)
	case "failed to launch plugin":
		return m.Label("editor.log.failedToLaunchPlugin", source)
	case "failed to load gizmo wire material":
		return m.Label("editor.log.failedToLoadGizmoWireMaterial", source)
	case "failed to load previous material for undo":
		return m.Label("editor.log.failedToLoadPreviousMaterialForUndo", source)
	case "failed to load skinned picking material":
		return m.Label("editor.log.failedToLoadSkinnedPickingMaterial", source)
	case "failed to load sprite picking material":
		return m.Label("editor.log.failedToLoadSpritePickingMaterial", source)
	case "failed to load sprite selection material":
		return m.Label("editor.log.failedToLoadSpriteSelectionMaterial", source)
	case "failed to load the file browser overlay":
		return m.Label("editor.log.failedToLoadTheFileBrowserOverlay", source)
	case "failed to load the grid material":
		return m.Label("editor.log.failedToLoadTheGridMaterial", source)
	case "failed to load the mesh data":
		return m.Label("editor.log.failedToLoadTheMeshData", source)
	case "failed to load the music data":
		return m.Label("editor.log.failedToLoadTheMusicData", source)
	case "failed to load the primitive material":
		return m.Label("editor.log.failedToLoadThePrimitiveMaterial", source)
	case "failed to load the re-imported content from cache":
		return m.Label("editor.log.failedToLoadTheReImportedContentFromCache", source)
	case "failed to load the settings for the editor":
		return m.Label("editor.log.failedToLoadTheSettingsForTheEditor", source)
	case "failed to load the sound data":
		return m.Label("editor.log.failedToLoadTheSoundData", source)
	case "failed to load the stage":
		return m.Label("editor.log.failedToLoadTheStage", source)
	case "failed to load the table of contents view":
		return m.Label("editor.log.failedToLoadTheTableOfContentsView", source)
	case "failed to load the template file":
		return m.Label("editor.log.failedToLoadTheTemplateFile", source)
	case "failed to load the texture":
		return m.Label("editor.log.failedToLoadTheTexture", source)
	case "failed to load transform wire material":
		return m.Label("editor.log.failedToLoadTransformWireMaterial", source)
	case "failed to load vertex snap marker material":
		return m.Label("editor.log.failedToLoadVertexSnapMarkerMaterial", source)
	case "failed to locate the entity binding data":
		return m.Label("editor.log.failedToLocateTheEntityBindingData", source)
	case "failed to locate the log file path":
		return m.Label("editor.log.failedToLocateTheLogFilePath", source)
	case "failed to locate the log folder path":
		return m.Label("editor.log.failedToLocateTheLogFolderPath", source)
	case "failed to open entity picker":
		return m.Label("editor.log.failedToOpenEntityPicker", source)
	case "failed to open explorer for the selected content":
		return m.Label("editor.log.failedToOpenExplorerForTheSelectedContent", source)
	case "failed to open gameplay component dialog":
		return m.Label("editor.log.failedToOpenGameplayComponentDialog", source)
	case "failed to open plugins folder":
		return m.Label("editor.log.failedToOpenPluginsFolder", source)
	case "failed to open the file browser to folder":
		return m.Label("editor.log.failedToOpenTheFileBrowserToFolder", source)
	case "failed to open the file browser to the folder":
		return m.Label("editor.log.failedToOpenTheFileBrowserToTheFolder", source)
	case "failed to open the log file":
		return m.Label("editor.log.failedToOpenTheLogFile", source)
	case "failed to open the project":
		return m.Label("editor.log.failedToOpenTheProject", source)
	case "failed to overwrite keyboard shortcuts":
		return m.Label("editor.log.failedToOverwriteKeyboardShortcuts", source)
	case "failed to package game content":
		return m.Label("editor.log.failedToPackageGameContent", source)
	case "failed to parse action palette index":
		return m.Label("editor.log.failedToParseActionPaletteIndex", source)
	case "failed to parse regenerated engine go.mod":
		return m.Label("editor.log.failedToParseRegeneratedEngineGoMod", source)
	case "failed to parse the html template file":
		return m.Label("editor.log.failedToParseTheHtmlTemplateFile", source)
	case "failed to parse the index of the context option":
		return m.Label("editor.log.failedToParseTheIndexOfTheContextOption", source)
	case "failed to persist keyboard shortcut settings":
		return m.Label("editor.log.failedToPersistKeyboardShortcutSettings", source)
	case "failed to persist plugin enabled state":
		return m.Label("editor.log.failedToPersistPluginEnabledState", source)
	case "failed to persist workspace settings":
		return m.Label("editor.log.failedToPersistWorkspaceSettings", source)
	case "failed to play the audio clip":
		return m.Label("editor.log.failedToPlayTheAudioClip", source)
	case "failed to preview texture":
		return m.Label("editor.log.failedToPreviewTexture", source)
	case "failed to process Git URL":
		return m.Label("editor.log.failedToProcessGitURL", source)
	case "failed to process content":
		return m.Label("editor.log.failedToProcessContent", source)
	case "failed to re-import the content":
		return m.Label("editor.log.failedToReImportTheContent", source)
	case "failed to read APK output folder":
		return m.Label("editor.log.failedToReadAPKOutputFolder", source)
	case "failed to read AndroidManifest.xml":
		return m.Label("editor.log.failedToReadAndroidManifestXml", source)
	case "failed to read Jump List exclusions":
		return m.Label("editor.log.failedToReadJumpListExclusions", source)
	case "failed to read MainActivity.java":
		return m.Label("editor.log.failedToReadMainActivityJava", source)
	case "failed to read Windows Jump List projects":
		return m.Label("editor.log.failedToReadWindowsJumpListProjects", source)
	case "failed to read asset tooltip":
		return m.Label("editor.log.failedToReadAssetTooltip", source)
	case "failed to read build.gradle.kts":
		return m.Label("editor.log.failedToReadBuildGradleKts", source)
	case "failed to read editor picking texture":
		return m.Label("editor.log.failedToReadEditorPickingTexture", source)
	case "failed to read regenerated engine go.mod":
		return m.Label("editor.log.failedToReadRegeneratedEngineGoMod", source)
	case "failed to read settings.gradle.kts":
		return m.Label("editor.log.failedToReadSettingsGradleKts", source)
	case "failed to read strings.xml":
		return m.Label("editor.log.failedToReadStringsXml", source)
	case "failed to read the cache database":
		return m.Label("editor.log.failedToReadTheCacheDatabase", source)
	case "failed to read the cache for content":
		return m.Label("editor.log.failedToReadTheCacheForContent", source)
	case "failed to read the cached content":
		return m.Label("editor.log.failedToReadTheCachedContent", source)
	case "failed to read the content to spawn from cache":
		return m.Label("editor.log.failedToReadTheContentToSpawnFromCache", source)
	case "failed to read the editor application icon":
		return m.Label("editor.log.failedToReadTheEditorApplicationIcon", source)
	case "failed to read the entry point stage":
		return m.Label("editor.log.failedToReadTheEntryPointStage", source)
	case "failed to read the entry point stage id from the asset database":
		return m.Label("editor.log.failedToReadTheEntryPointStageIdFromTheAssetDatabase", source)
	case "failed to read the html template file":
		return m.Label("editor.log.failedToReadTheHtmlTemplateFile", source)
	case "failed to read the mesh for entity":
		return m.Label("editor.log.failedToReadTheMeshForEntity", source)
	case "failed to read the mesh preview image from GPU":
		return m.Label("editor.log.failedToReadTheMeshPreviewImageFromGPU", source)
	case "failed to read the mesh preview image from GPU, result was empty":
		return m.Label("editor.log.failedToReadTheMeshPreviewImageFromGPUResultWasEmpty", source)
	case "failed to read the table of contents file":
		return m.Label("editor.log.failedToReadTheTableOfContentsFile", source)
	case "failed to read the template file":
		return m.Label("editor.log.failedToReadTheTemplateFile", source)
	case "failed to rebuild menu bar tabs":
		return m.Label("editor.log.failedToRebuildMenuBarTabs", source)
	case "failed to refresh constraint gizmo":
		return m.Label("editor.log.failedToRefreshConstraintGizmo", source)
	case "failed to refresh entity data":
		return m.Label("editor.log.failedToRefreshEntityData", source)
	case "failed to register editor action":
		return m.Label("editor.log.failedToRegisterEditorAction", source)
	case "failed to remove Git plugin from storage":
		return m.Label("editor.log.failedToRemoveGitPluginFromStorage", source)
	case "failed to remove recent project":
		return m.Label("editor.log.failedToRemoveRecentProject", source)
	case "failed to resolve plugins folder for recompile":
		return m.Label("editor.log.failedToResolvePluginsFolderForRecompile", source)
	case "failed to restore default render view":
		return m.Label("editor.log.failedToRestoreDefaultRenderView", source)
	case "failed to restore material parameters":
		return m.Label("editor.log.failedToRestoreMaterialParameters", source)
	case "failed to restore shader property":
		return m.Label("editor.log.failedToRestoreShaderProperty", source)
	case "failed to restore shader values":
		return m.Label("editor.log.failedToRestoreShaderValues", source)
	case "failed to run go mod tidy on plugin-augmented editor build":
		return m.Label("editor.log.failedToRunGoModTidyOnPluginAugmentedEditorBuild", source)
	case "failed to save editor settings after grid toggle":
		return m.Label("editor.log.failedToSaveEditorSettingsAfterGridToggle", source)
	case "failed to save recent project":
		return m.Label("editor.log.failedToSaveRecentProject", source)
	case "failed to save the editor settings":
		return m.Label("editor.log.failedToSaveTheEditorSettings", source)
	case "failed to serialize the table of contents":
		return m.Label("editor.log.failedToSerializeTheTableOfContents", source)
	case "failed to serialize the table of contents to file":
		return m.Label("editor.log.failedToSerializeTheTableOfContentsToFile", source)
	case "failed to set Windows editor identity":
		return m.Label("editor.log.failedToSetWindowsEditorIdentity", source)
	case "failed to show GUID prompt":
		return m.Label("editor.log.failedToShowGUIDPrompt", source)
	case "failed to show action palette":
		return m.Label("editor.log.failedToShowActionPalette", source)
	case "failed to show content menu":
		return m.Label("editor.log.failedToShowContentMenu", source)
	case "failed to show engine error":
		return m.Label("editor.log.failedToShowEngineError", source)
	case "failed to show engine options":
		return m.Label("editor.log.failedToShowEngineOptions", source)
	case "failed to show load error":
		return m.Label("editor.log.failedToShowLoadError", source)
	case "failed to show plugin folder picker":
		return m.Label("editor.log.failedToShowPluginFolderPicker", source)
	case "failed to spawn the entity from entity template":
		return m.Label("editor.log.failedToSpawnTheEntityFromEntityTemplate", source)
	case "failed to spawn the template":
		return m.Label("editor.log.failedToSpawnTheTemplate", source)
	case "failed to start Gradle build":
		return m.Label("editor.log.failedToStartGradleBuild", source)
	case "failed to start Gradle clean":
		return m.Label("editor.log.failedToStartGradleClean", source)
	case "failed to stat import path":
		return m.Label("editor.log.failedToStatImportPath", source)
	case "failed to update the Windows Jump List":
		return m.Label("editor.log.failedToUpdateTheWindowsJumpList", source)
	case "failed to update the enabled state of the plugin":
		return m.Label("editor.log.failedToUpdateTheEnabledStateOfThePlugin", source)
	case "failed to write keyboard shortcuts":
		return m.Label("editor.log.failedToWriteKeyboardShortcuts", source)
	case "failed to write regenerated engine go.mod":
		return m.Label("editor.log.failedToWriteRegeneratedEngineGoMod", source)
	case "failed to write the mesh preview image cache file":
		return m.Label("editor.log.failedToWriteTheMeshPreviewImageCacheFile", source)
	case "failed to write updated AndroidManifest.xml":
		return m.Label("editor.log.failedToWriteUpdatedAndroidManifestXml", source)
	case "failed to write updated MainActivity.java":
		return m.Label("editor.log.failedToWriteUpdatedMainActivityJava", source)
	case "failed to write updated build.gradle.kts":
		return m.Label("editor.log.failedToWriteUpdatedBuildGradleKts", source)
	case "failed to write updated settings.gradle.kts":
		return m.Label("editor.log.failedToWriteUpdatedSettingsGradleKts", source)
	case "failed to write updated strings.xml":
		return m.Label("editor.log.failedToWriteUpdatedStringsXml", source)
	case "failed while reading process logs":
		return m.Label("editor.log.failedWhileReadingProcessLogs", source)
	case "finish the current script or recording first":
		return m.Label("editor.log.finishTheCurrentScriptOrRecordingFirst", source)
	case "finish the current viewport operation first":
		return m.Label("editor.log.finishTheCurrentViewportOperationFirst", source)
	case "go mod tidy emitted diagnostics on plugin-augmented editor build":
		return m.Label("editor.log.goModTidyEmittedDiagnosticsOnPluginAugmentedEditorBuild", source)
	case "hex2rgb: failed to parse hex string":
		return m.Label("editor.log.hex2rgbFailedToParseHexString", source)
	case "id is required":
		return m.Label("editor.log.idIsRequired", source)
	case "installing APK via ADB":
		return m.Label("editor.log.installingAPKViaADB", source)
	case "invalid component bound":
		return m.Label("editor.log.invalidComponentBound", source)
	case "invalid component default":
		return m.Label("editor.log.invalidComponentDefault", source)
	case "invalid component metadata":
		return m.Label("editor.log.invalidComponentMetadata", source)
	case "invalid game_host/input_actions.json":
		return m.Label("editor.log.invalidGameHostInputActionsJson", source)
	case "invalid reflected field metadata":
		return m.Label("editor.log.invalidReflectedFieldMetadata", source)
	case "invalid shader field default":
		return m.Label("editor.log.invalidShaderFieldDefault", source)
	case "invalid sprite metadata":
		return m.Label("editor.log.invalidSpriteMetadata", source)
	case "jobId must be a string":
		return m.Label("editor.log.jobIdMustBeAString", source)
	case "launching app via ADB":
		return m.Label("editor.log.launchingAppViaADB", source)
	case "list edit":
		return m.Label("editor.log.listEdit", source)
	case "loading Motion controls":
		return m.Label("editor.log.loadingMotionControls", source)
	case "loading Motion preview":
		return m.Label("editor.log.loadingMotionPreview", source)
	case "loading effect":
		return m.Label("editor.log.loadingEffect", source)
	case "loading effect controls":
		return m.Label("editor.log.loadingEffectControls", source)
	case "loading streaming texture":
		return m.Label("editor.log.loadingStreamingTexture", source)
	case "mesh content did not contain any meshes":
		return m.Label("editor.log.meshContentDidNotContainAnyMeshes", source)
	case "missing shape for rigid body wireframe":
		return m.Label("editor.log.missingShapeForRigidBodyWireframe", source)
	case "model saved, updating debug assets":
		return m.Label("editor.log.modelSavedUpdatingDebugAssets", source)
	case "moving terrain":
		return m.Label("editor.log.movingTerrain", source)
	case "nine-slice preview":
		return m.Label("editor.log.nineSlicePreview", source)
	case "no material provided for SpawnMesh, will use fallback material":
		return m.Label("editor.log.noMaterialProvidedForSpawnMeshWillUseFallbackMaterial", source)
	case "nothing bound to OnCreate, doing nothing":
		return m.Label("editor.log.nothingBoundToOnCreateDoingNothing", source)
	case "nothing bound to OnOpen, doing nothing":
		return m.Label("editor.log.nothingBoundToOnOpenDoingNothing", source)
	case "nothing copied to paste":
		return m.Label("editor.log.nothingCopiedToPaste", source)
	case "nothing is selected":
		return m.Label("editor.log.nothingIsSelected", source)
	case "nothing selected to create a table of contents for":
		return m.Label("editor.log.nothingSelectedToCreateATableOfContentsFor", source)
	case "onClose was not set on the ContentSelector":
		return m.Label("editor.log.onCloseWasNotSetOnTheContentSelector", source)
	case "open Stage first":
		return m.Label("editor.log.openStageFirst", source)
	case "opening Content":
		return m.Label("editor.log.openingContent", source)
	case "opening VFX":
		return m.Label("editor.log.openingVFX", source)
	case "opening folder settings":
		return m.Label("editor.log.openingFolderSettings", source)
	case "opening package review":
		return m.Label("editor.log.openingPackageReview", source)
	case "opening reimport":
		return m.Label("editor.log.openingReimport", source)
	case "opening sprite editor":
		return m.Label("editor.log.openingSpriteEditor", source)
	case "overwriting template":
		return m.Label("editor.log.overwritingTemplate", source)
	case "package line not found":
		return m.Label("editor.log.packageLineNotFound", source)
	case "package menu":
		return m.Label("editor.log.packageMenu", source)
	case "pasted entity data values":
		return m.Label("editor.log.pastedEntityDataValues", source)
	case "path or script is required":
		return m.Label("editor.log.pathOrScriptIsRequired", source)
	case "paths did not produce importable content":
		return m.Label("editor.log.pathsDidNotProduceImportableContent", source)
	case "placing glTF hierarchy":
		return m.Label("editor.log.placingGlTFHierarchy", source)
	case "planning glTF placement":
		return m.Label("editor.log.planningGlTFPlacement", source)
	case "playtest failed":
		return m.Label("editor.log.playtestFailed", source)
	case "playtest passed":
		return m.Label("editor.log.playtestPassed", source)
	case "plugin has disallowed replace directive in go.mod; only 'kaijuengine.com' may be replaced":
		return m.Label("editor.log.pluginHasDisallowedReplaceDirectiveInGoModOnlyKaijuengineComMay", source)
	case "plugin rebuild failed":
		return m.Label("editor.log.pluginRebuildFailed", source)
	case "plugin restart acknowledgement failed":
		return m.Label("editor.log.pluginRestartAcknowledgementFailed", source)
	case "preserving missing entity binding":
		return m.Label("editor.log.preservingMissingEntityBinding", source)
	case "preserving previous component after schema refresh failed":
		return m.Label("editor.log.preservingPreviousComponentAfterSchemaRefreshFailed", source)
	case "preserving unresolved entity binding":
		return m.Label("editor.log.preservingUnresolvedEntityBinding", source)
	case "previewing effect":
		return m.Label("editor.log.previewingEffect", source)
	case "primitive must be cube, sphere, plane, capsule, cylinder, cone, or arrow":
		return m.Label("editor.log.primitiveMustBeCubeSpherePlaneCapsuleCylinderConeOrArrow", source)
	case "process exited with error":
		return m.Label("editor.log.processExitedWithError", source)
	case "project build failed":
		return m.Label("editor.log.projectBuildFailed", source)
	case "project created":
		return m.Label("editor.log.projectCreated", source)
	case "project engine configured":
		return m.Label("editor.log.projectEngineConfigured", source)
	case "project template copy complete":
		return m.Label("editor.log.projectTemplateCopyComplete", source)
	case "project upgraded":
		return m.Label("editor.log.projectUpgraded", source)
	case "reading folder settings":
		return m.Label("editor.log.readingFolderSettings", source)
	case "reading packaging rules":
		return m.Label("editor.log.readingPackagingRules", source)
	case "reading texture for sprite editor":
		return m.Label("editor.log.readingTextureForSpriteEditor", source)
	case "reading through project code to find bindable data":
		return m.Label("editor.log.readingThroughProjectCodeToFindBindableData", source)
	case "rebuilding folder geometry":
		return m.Label("editor.log.rebuildingFolderGeometry", source)
	case "refreshing Content":
		return m.Label("editor.log.refreshingContent", source)
	case "refreshing package review":
		return m.Label("editor.log.refreshingPackageReview", source)
	case "refreshing particle meshes":
		return m.Label("editor.log.refreshingParticleMeshes", source)
	case "reloading effect":
		return m.Label("editor.log.reloadingEffect", source)
	case "reloading texture":
		return m.Label("editor.log.reloadingTexture", source)
	case "removing package rule":
		return m.Label("editor.log.removingPackageRule", source)
	case "renaming Content":
		return m.Label("editor.log.renamingContent", source)
	case "requestChangeGuid failed, could not read id in cache":
		return m.Label("editor.log.requestChangeGuidFailedCouldNotReadIdInCache", source)
	case "restore nested field":
		return m.Label("editor.log.restoreNestedField", source)
	case "saving content tags":
		return m.Label("editor.log.savingContentTags", source)
	case "saving folder settings":
		return m.Label("editor.log.savingFolderSettings", source)
	case "saving table of contents":
		return m.Label("editor.log.savingTableOfContents", source)
	case "saving texture filter":
		return m.Label("editor.log.savingTextureFilter", source)
	case "saving texture metadata":
		return m.Label("editor.log.savingTextureMetadata", source)
	case "select a new subfolder for the plugin":
		return m.Label("editor.log.selectANewSubfolderForThePlugin", source)
	case "selected entity has no parent":
		return m.Label("editor.log.selectedEntityHasNoParent", source)
	case "selected entity is locked":
		return m.Label("editor.log.selectedEntityIsLocked", source)
	case "selected entity is not available":
		return m.Label("editor.log.selectedEntityIsNotAvailable", source)
	case "selected entity was not removed from parent":
		return m.Label("editor.log.selectedEntityWasNotRemovedFromParent", source)
	case "setting VFX grid":
		return m.Label("editor.log.settingVFXGrid", source)
	case "setting VFX lighting":
		return m.Label("editor.log.settingVFXLighting", source)
	case "showing reimport":
		return m.Label("editor.log.showingReimport", source)
	case "skipping invalid SVG":
		return m.Label("editor.log.skippingInvalidSVG", source)
	case "skipping invalid Terrain":
		return m.Label("editor.log.skippingInvalidTerrain", source)
	case "stage actor rename was not focused":
		return m.Label("editor.log.stageActorRenameWasNotFocused", source)
	case "stage binding preparation failed":
		return m.Label("editor.log.stageBindingPreparationFailed", source)
	case "stage content panel was not changed":
		return m.Label("editor.log.stageContentPanelWasNotChanged", source)
	case "stage details panel was not changed":
		return m.Label("editor.log.stageDetailsPanelWasNotChanged", source)
	case "stage hierarchy panel was not changed":
		return m.Label("editor.log.stageHierarchyPanelWasNotChanged", source)
	case "stage import failed":
		return m.Label("editor.log.stageImportFailed", source)
	case "stage selection was not aligned with view":
		return m.Label("editor.log.stageSelectionWasNotAlignedWithView", source)
	case "stage selection was not focused":
		return m.Label("editor.log.stageSelectionWasNotFocused", source)
	case "stage transform tool was not changed":
		return m.Label("editor.log.stageTransformToolWasNotChanged", source)
	case "stage viewport is not ready for transform tool hotkeys":
		return m.Label("editor.log.stageViewportIsNotReadyForTransformToolHotkeys", source)
	case "stage viewport layout was not changed":
		return m.Label("editor.log.stageViewportLayoutWasNotChanged", source)
	case "stage wireframe transform tool was not changed":
		return m.Label("editor.log.stageWireframeTransformToolWasNotChanged", source)
	case "stage workspace is not available":
		return m.Label("editor.log.stageWorkspaceIsNotAvailable", source)
	case "starting build of Go code for Android":
		return m.Label("editor.log.startingBuildOfGoCodeForAndroid", source)
	case "startup plugin rebuild failed":
		return m.Label("editor.log.startupPluginRebuildFailed", source)
	case "streaming setting saved but material reload failed":
		return m.Label("editor.log.streamingSettingSavedButMaterialReloadFailed", source)
	case "successfully packaged game content":
		return m.Label("editor.log.successfullyPackagedGameContent", source)
	case "successfully re-import the content":
		return m.Label("editor.log.successfullyReImportTheContent", source)
	case "text input is focused":
		return m.Label("editor.log.textInputIsFocused", source)
	case "the Android project was not found, creating it":
		return m.Label("editor.log.theAndroidProjectWasNotFoundCreatingIt", source)
	case "the AndroidManifest.xml doesn't exist":
		return m.Label("editor.log.theAndroidManifestXmlDoesnTExist", source)
	case "the ApplicationId was not set in the project settings":
		return m.Label("editor.log.theApplicationIdWasNotSetInTheProjectSettings", source)
	case "the MainActivity.java doesn't exist":
		return m.Label("editor.log.theMainActivityJavaDoesnTExist", source)
	case "the OnConfirm call has not been set, nothing to do":
		return m.Label("editor.log.theOnConfirmCallHasNotBeenSetNothingToDo", source)
	case "the content is already in the table of contents":
		return m.Label("editor.log.theContentIsAlreadyInTheTableOfContents", source)
	case "the copied data doesn't match the target":
		return m.Label("editor.log.theCopiedDataDoesnTMatchTheTarget", source)
	case "the copied data field count doesn't match for the paste":
		return m.Label("editor.log.theCopiedDataFieldCountDoesnTMatchForThePaste", source)
	case "the copied data field type doesn't match for the paste":
		return m.Label("editor.log.theCopiedDataFieldTypeDoesnTMatchForThePaste", source)
	case "the editor is already in the process of recompiling, please wait":
		return m.Label("editor.log.theEditorIsAlreadyInTheProcessOfRecompilingPleaseWait", source)
	case "the index from the context menu was not valid":
		return m.Label("editor.log.theIndexFromTheContextMenuWasNotValid", source)
	case "the input prompt didn't have a OnConfirm set, nothing to do":
		return m.Label("editor.log.theInputPromptDidnTHaveAOnConfirmSetNothingToDo", source)
	case "the material wasn't found in the cache to redo, which is unexpected":
		return m.Label("editor.log.theMaterialWasnTFoundInTheCacheToRedoWhichIs", source)
	case "the project game host file is already created, skipping it's creation":
		return m.Label("editor.log.theProjectGameHostFileIsAlreadyCreatedSkippingItSCreation", source)
	case "the selected content is not audio":
		return m.Label("editor.log.theSelectedContentIsNotAudio", source)
	case "the settings.gradle.kts doesn't exist":
		return m.Label("editor.log.theSettingsGradleKtsDoesnTExist", source)
	case "the strings.xml doesn't exist":
		return m.Label("editor.log.theStringsXmlDoesnTExist", source)
	case "the tag is already applied to the content, skipping":
		return m.Label("editor.log.theTagIsAlreadyAppliedToTheContentSkipping", source)
	case "the tag name supplied was empty, skipping":
		return m.Label("editor.log.theTagNameSuppliedWasEmptySkipping", source)
	case "there is an internal error in state for the editor's CameraEntityDataRenderer, show was called before any hide happened. Double selected the same target?":
		return m.Label("editor.log.thereIsAnInternalErrorInStateForTheEditorSCameraEntityDataRenderer", source)
	case "there is an internal error in state for the editor's RigidBodyEntityDataRenderer, show was called before any hide happened. Double selected the same target?":
		return m.Label("editor.log.thereIsAnInternalErrorInStateForTheEditorSRigidBodyEntityDataRenderer", source)
	case "there was an error saving the project settings during setupCamera":
		return m.Label("editor.log.thereWasAnErrorSavingTheProjectSettingsDuringSetupCamera", source)
	case "tool unavailable":
		return m.Label("editor.log.toolUnavailable", source)
	case "unexpected tag string value for bool, expected 'true' or 'false'":
		return m.Label("editor.log.unexpectedTagStringValueForBoolExpectedTrueOrFalse", source)
	case "unknown constraint chain kind":
		return m.Label("editor.log.unknownConstraintChainKind", source)
	case "unknown path has been selected":
		return m.Label("editor.log.unknownPathHasBeenSelected", source)
	case "unknown platform":
		return m.Label("editor.log.unknownPlatform", source)
	case "update dialog":
		return m.Label("editor.log.updateDialog", source)
	case "updated editor failed plugin or build validation":
		return m.Label("editor.log.updatedEditorFailedPluginOrBuildValidation", source)
	case "updated the table of contents file":
		return m.Label("editor.log.updatedTheTableOfContentsFile", source)
	case "updating debug content":
		return m.Label("editor.log.updatingDebugContent", source)
	case "updating streaming virtual texture":
		return m.Label("editor.log.updatingStreamingVirtualTexture", source)
	case "use an attached editor MCP session":
		return m.Label("editor.log.useAnAttachedEditorMCPSession", source)
	case "visible is required":
		return m.Label("editor.log.visibleIsRequired", source)
	case "wait for a game frame with a camera":
		return m.Label("editor.log.waitForAGameFrameWithACamera", source)
	case "workspace is not available":
		return m.Label("editor.log.workspaceIsNotAvailable", source)
	case "workspace is required":
		return m.Label("editor.log.workspaceIsRequired", source)
	case "writing initial debug index":
		return m.Label("editor.log.writingInitialDebugIndex", source)
	}
	return source
}
