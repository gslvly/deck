using System;
using System.Runtime.InteropServices;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Interop;
using System.Windows.Markup;
using System.Windows.Media;
using System.Windows.Shapes;

namespace Deck
{
    internal static partial class DarkTheme
    {
        public static void ApplyToApplication(Application app)
        {
            if (app == null) return;
            const string xaml = @"
<ResourceDictionary xmlns=""http://schemas.microsoft.com/winfx/2006/xaml/presentation""
                    xmlns:x=""http://schemas.microsoft.com/winfx/2006/xaml"">

  <!-- Dark ScrollBar (also styles Microsoft.Terminal.Wpf internal ScrollBar) -->
  <Style x:Key=""DeckScrollThumb"" TargetType=""{x:Type Thumb}"">
    <Setter Property=""OverridesDefaultStyle"" Value=""True"" />
    <Setter Property=""IsTabStop"" Value=""False"" />
    <Setter Property=""Template"">
      <Setter.Value>
        <ControlTemplate TargetType=""{x:Type Thumb}"">
          <Border x:Name=""ThumbBorder""
                  Background=""#3E3E44""
                  CornerRadius=""4""
                  Margin=""2"" />
          <ControlTemplate.Triggers>
            <Trigger Property=""IsMouseOver"" Value=""True"">
              <Setter TargetName=""ThumbBorder"" Property=""Background"" Value=""#56565E"" />
            </Trigger>
            <Trigger Property=""IsDragging"" Value=""True"">
              <Setter TargetName=""ThumbBorder"" Property=""Background"" Value=""#6E6E78"" />
            </Trigger>
          </ControlTemplate.Triggers>
        </ControlTemplate>
      </Setter.Value>
    </Setter>
  </Style>

  <Style x:Key=""DeckScrollPageButton"" TargetType=""{x:Type RepeatButton}"">
    <Setter Property=""OverridesDefaultStyle"" Value=""True"" />
    <Setter Property=""Background"" Value=""Transparent"" />
    <Setter Property=""Focusable"" Value=""False"" />
    <Setter Property=""IsTabStop"" Value=""False"" />
    <Setter Property=""Template"">
      <Setter.Value>
        <ControlTemplate TargetType=""{x:Type RepeatButton}"">
          <Rectangle Fill=""Transparent"" />
        </ControlTemplate>
      </Setter.Value>
    </Setter>
  </Style>

  <Style TargetType=""{x:Type ScrollBar}"">
    <Setter Property=""Stylus.IsPressAndHoldEnabled"" Value=""False"" />
    <Setter Property=""Stylus.IsFlicksEnabled"" Value=""False"" />
    <Setter Property=""Background"" Value=""Transparent"" />
    <Setter Property=""BorderThickness"" Value=""0"" />
    <Setter Property=""Width"" Value=""10"" />
    <Setter Property=""MinWidth"" Value=""10"" />
    <Setter Property=""Template"">
      <Setter.Value>
        <ControlTemplate TargetType=""{x:Type ScrollBar}"">
          <Grid x:Name=""Bg"" Background=""{TemplateBinding Background}"" SnapsToDevicePixels=""True"">
            <Track x:Name=""PART_Track"" IsDirectionReversed=""True"">
              <Track.DecreaseRepeatButton>
                <RepeatButton Command=""{x:Static ScrollBar.PageUpCommand}"" Style=""{StaticResource DeckScrollPageButton}"" />
              </Track.DecreaseRepeatButton>
              <Track.IncreaseRepeatButton>
                <RepeatButton Command=""{x:Static ScrollBar.PageDownCommand}"" Style=""{StaticResource DeckScrollPageButton}"" />
              </Track.IncreaseRepeatButton>
              <Track.Thumb>
                <Thumb Style=""{StaticResource DeckScrollThumb}"" />
              </Track.Thumb>
            </Track>
          </Grid>
        </ControlTemplate>
      </Setter.Value>
    </Setter>
    <Style.Triggers>
      <Trigger Property=""Orientation"" Value=""Horizontal"">
        <Setter Property=""Width"" Value=""Auto"" />
        <Setter Property=""MinWidth"" Value=""0"" />
        <Setter Property=""Height"" Value=""8"" />
        <Setter Property=""MinHeight"" Value=""8"" />
        <Setter Property=""Template"">
          <Setter.Value>
            <ControlTemplate TargetType=""{x:Type ScrollBar}"">
              <Grid x:Name=""Bg"" Background=""{TemplateBinding Background}"" SnapsToDevicePixels=""True"">
                <Track x:Name=""PART_Track"">
                  <Track.DecreaseRepeatButton>
                    <RepeatButton Command=""{x:Static ScrollBar.PageLeftCommand}"" Style=""{StaticResource DeckScrollPageButton}"" />
                  </Track.DecreaseRepeatButton>
                  <Track.IncreaseRepeatButton>
                    <RepeatButton Command=""{x:Static ScrollBar.PageRightCommand}"" Style=""{StaticResource DeckScrollPageButton}"" />
                  </Track.IncreaseRepeatButton>
                  <Track.Thumb>
                    <Thumb Style=""{StaticResource DeckScrollThumb}"" />
                  </Track.Thumb>
                </Track>
              </Grid>
            </ControlTemplate>
          </Setter.Value>
        </Setter>
      </Trigger>
    </Style.Triggers>
  </Style>

  <Style TargetType=""{x:Type ScrollViewer}"">
    <Setter Property=""Background"" Value=""Transparent"" />
  </Style>

  <!-- Dark ContextMenu -->
  <Style TargetType=""{x:Type ContextMenu}"">
    <Setter Property=""OverridesDefaultStyle"" Value=""True"" />
    <Setter Property=""SnapsToDevicePixels"" Value=""True"" />
    <Setter Property=""FontFamily"" Value=""Segoe UI, Microsoft YaHei UI, Microsoft YaHei"" />
    <Setter Property=""FontSize"" Value=""12.5"" />
    <Setter Property=""Foreground"" Value=""#E4E4E7"" />
    <Setter Property=""HasDropShadow"" Value=""True"" />
    <Setter Property=""Template"">
      <Setter.Value>
        <ControlTemplate TargetType=""{x:Type ContextMenu}"">
          <Border Background=""#202024""
                  BorderBrush=""#36363D""
                  BorderThickness=""1""
                  CornerRadius=""6""
                  Padding=""4""
                  MinWidth=""176"">
            <StackPanel IsItemsHost=""True"" KeyboardNavigation.DirectionalNavigation=""Cycle"" />
          </Border>
        </ControlTemplate>
      </Setter.Value>
    </Setter>
  </Style>

  <!-- Dark MenuItem -->
  <Style TargetType=""{x:Type MenuItem}"">
    <Setter Property=""OverridesDefaultStyle"" Value=""True"" />
    <Setter Property=""Foreground"" Value=""#E4E4E7"" />
    <Setter Property=""FontFamily"" Value=""Segoe UI, Microsoft YaHei UI, Microsoft YaHei"" />
    <Setter Property=""FontSize"" Value=""12.5"" />
    <Setter Property=""Template"">
      <Setter.Value>
        <ControlTemplate TargetType=""{x:Type MenuItem}"">
          <Border x:Name=""ItemBg""
                  Background=""Transparent""
                  CornerRadius=""4""
                  Padding=""10,6,12,6""
                  Margin=""0,1"">
            <Grid>
              <Grid.ColumnDefinitions>
                <ColumnDefinition Width=""*"" />
                <ColumnDefinition Width=""Auto"" />
              </Grid.ColumnDefinitions>
              <ContentPresenter Grid.Column=""0""
                                ContentSource=""Header""
                                RecognizesAccessKey=""True""
                                VerticalAlignment=""Center"" />
              <TextBlock Grid.Column=""1""
                         Text=""{TemplateBinding InputGestureText}""
                         Foreground=""#787882""
                         FontSize=""11.5""
                         Margin=""18,0,0,0""
                         VerticalAlignment=""Center"" />
            </Grid>
          </Border>
          <ControlTemplate.Triggers>
            <Trigger Property=""IsHighlighted"" Value=""True"">
              <Setter TargetName=""ItemBg"" Property=""Background"" Value=""#2E3440"" />
            </Trigger>
            <Trigger Property=""IsEnabled"" Value=""False"">
              <Setter Property=""Foreground"" Value=""#5E5E66"" />
            </Trigger>
          </ControlTemplate.Triggers>
        </ControlTemplate>
      </Setter.Value>
    </Setter>
  </Style>

  <!-- Dark Menu Separator -->
  <Style x:Key=""{x:Static MenuItem.SeparatorStyleKey}"" TargetType=""{x:Type Separator}"">
    <Setter Property=""Height"" Value=""1"" />
    <Setter Property=""Margin"" Value=""6,4"" />
    <Setter Property=""Template"">
      <Setter.Value>
        <ControlTemplate TargetType=""{x:Type Separator}"">
          <Border Height=""1"" Background=""#323239"" />
        </ControlTemplate>
      </Setter.Value>
    </Setter>
  </Style>

  <!-- Dark ToolTip -->
  <Style TargetType=""{x:Type ToolTip}"">
    <Setter Property=""OverridesDefaultStyle"" Value=""True"" />
    <Setter Property=""HasDropShadow"" Value=""True"" />
    <Setter Property=""FontFamily"" Value=""Segoe UI, Microsoft YaHei UI, Microsoft YaHei"" />
    <Setter Property=""FontSize"" Value=""12"" />
    <Setter Property=""Foreground"" Value=""#E4E4E7"" />
    <Setter Property=""Template"">
      <Setter.Value>
        <ControlTemplate TargetType=""{x:Type ToolTip}"">
          <Border Background=""#232328""
                  BorderBrush=""#3C3C44""
                  BorderThickness=""1""
                  CornerRadius=""4""
                  Padding=""8,5"">
            <ContentPresenter />
          </Border>
        </ControlTemplate>
      </Setter.Value>
    </Setter>
  </Style>
</ResourceDictionary>";

            try
            {
                var dict = (ResourceDictionary)XamlReader.Parse(xaml);
                app.Resources.MergedDictionaries.Add(dict);
            }
            catch (Exception ex)
            {
                Log.Error("Failed to apply dark theme resources", ex);
            }
        }
    }
}
